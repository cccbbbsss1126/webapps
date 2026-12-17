// 브랜드커넥트 이미지 일괄 다운로더 (Windows exe)
//
// 상품 페이지 주소를 붙여넣고 엔터를 누르면, 페이지 HTML에서 이미지 주소를
// 수집해 고화질 우선으로 프로그램 옆 brandconnect-images 폴더에 저장합니다.
package main

import (
	"bufio"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var (
	imgTagRe   = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	attrRe     = regexp.MustCompile(`(?is)([a-zA-Z][a-zA-Z0-9_-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	metaImgRe  = regexp.MustCompile(`(?is)<meta\b[^>]*(?:property|name)\s*=\s*["'](?:og:image|twitter:image)["'][^>]*>`)
	bgURLRe    = regexp.MustCompile(`(?is)url\(\s*['"]?([^'")]+)['"]?\s*\)`)
	rawImgRe   = regexp.MustCompile(`(?i)https?://[^\s"'<>\\]+?\.(?:jpe?g|png|webp)(?:\?[^\s"'<>\\]*)?`)
	naverTypeW = regexp.MustCompile(`(?i)([?&]type=)w\d+`)
	naverTypeF = regexp.MustCompile(`(?i)([?&]type=)f\d+_\d+`)
	sizeParam  = regexp.MustCompile(`(?i)([?&](?:w|width|h|height)=)\d+`)
)

func main() {
	setupConsole()
	fmt.Println("===============================================")
	fmt.Println("  브랜드커넥트 이미지 일괄 다운로더")
	fmt.Println("===============================================")
	fmt.Println("상품 페이지 주소를 복사해서 붙여넣고 엔터를 누르세요.")
	fmt.Println("이미지는 프로그램 옆 brandconnect-images 폴더에 저장됩니다.")
	fmt.Println("끝내려면 아무것도 입력하지 말고 엔터를 누르세요.")
	fmt.Println()

	// 명령줄로 주소를 넘긴 경우 바로 실행합니다.
	if len(os.Args) > 1 {
		run(strings.TrimSpace(os.Args[1]))
		waitEnter()
		return
	}

	reader := bufio.NewReader(os.Stdin)
	for {
		fmt.Print("상품 페이지 주소: ")
		line, err := reader.ReadString('\n')
		line = strings.TrimSpace(line)
		if line == "" {
			if err != nil {
				break
			}
			break
		}
		run(line)
		fmt.Println()
	}
	fmt.Println("종료합니다.")
}

func waitEnter() {
	fmt.Println()
	fmt.Print("엔터를 누르면 종료합니다...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}

func run(pageURL string) {
	if !strings.HasPrefix(pageURL, "http://") && !strings.HasPrefix(pageURL, "https://") {
		pageURL = "https://" + pageURL
	}
	base, err := url.Parse(pageURL)
	if err != nil || base.Host == "" {
		fmt.Println("주소 형식이 올바르지 않습니다. 다시 확인해 주세요.")
		return
	}

	fmt.Println("페이지를 읽는 중입니다...")
	body, finalURL, err := fetch(pageURL, "")
	if err != nil {
		fmt.Println("페이지를 읽지 못했습니다:", err)
		fmt.Println("주소가 맞는지, 인터넷이 연결됐는지 확인해 주세요.")
		return
	}
	if finalURL != nil {
		base = finalURL
	}

	images := collectImages(string(body), base)
	if len(images) == 0 {
		fmt.Println("이미지를 찾지 못했습니다.")
		fmt.Println("로그인이 필요한 페이지이면 이미지가 안 보일 수 있습니다.")
		fmt.Println("이럴 때는 크롬 확장 버전을 사용해 주세요.")
		return
	}
	fmt.Printf("이미지 %d개를 찾았습니다. 다운로드합니다...\n", len(images))

	dir := outputDir(base)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Println("저장 폴더를 만들지 못했습니다:", err)
		return
	}

	saved, skipped, failed := downloadAll(images, dir, pageURL)
	fmt.Println()
	fmt.Printf("완료: %d개 저장, %d개 제외(작은 이미지), %d개 실패\n", saved, skipped, failed)
	fmt.Println("저장 위치:", dir)
}

// outputDir는 exe 파일 옆 brandconnect-images/호스트_날짜시각 폴더를 만듭니다.
func outputDir(base *url.URL) string {
	root := "."
	if exe, err := os.Executable(); err == nil {
		root = filepath.Dir(exe)
	}
	stamp := time.Now().Format("20060102_150405")
	name := strings.ReplaceAll(base.Host, ":", "_") + "_" + stamp
	return filepath.Join(root, "brandconnect-images", name)
}

func fetch(rawURL, referer string) ([]byte, *url.URL, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,image/*,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ko-KR,ko;q=0.9")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("서버 응답 %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return data, resp.Request.URL, err
}

// collectImages는 HTML에서 이미지 주소를 모아 고화질 후보를 앞에 둡니다.
func collectImages(doc string, base *url.URL) []string {
	seen := map[string]bool{}
	var out []string
	add := func(raw string) {
		raw = strings.TrimSpace(html.UnescapeString(raw))
		raw = strings.ReplaceAll(raw, `\/`, "/")
		if raw == "" || strings.HasPrefix(raw, "data:") {
			return
		}
		u, err := base.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return
		}
		if isLikelyIcon(u) {
			return
		}
		key := u.String()
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, key)
	}

	// 1) 대표 이미지(og:image)
	for _, tag := range metaImgRe.FindAllString(doc, -1) {
		if v := attr(tag, "content"); v != "" {
			add(v)
		}
	}
	// 2) img 태그: 원본 후보(data-*)와 srcset 최대 크기를 우선
	for _, tag := range imgTagRe.FindAllString(doc, -1) {
		if w := attr(tag, "width"); w != "" {
			if n, err := strconv.Atoi(strings.TrimSuffix(w, "px")); err == nil && n > 0 && n < 100 {
				continue // 작은 아이콘으로 보고 제외
			}
		}
		added := false
		for _, name := range []string{"data-original", "data-src", "data-lazy-src", "data-zoom-image"} {
			if v := attr(tag, name); v != "" {
				add(v)
				added = true
				break
			}
		}
		if v := attr(tag, "srcset"); v != "" {
			if best := largestSrcset(v); best != "" {
				add(best)
				added = true
			}
		}
		if !added {
			add(attr(tag, "src"))
		}
	}
	// 3) CSS 배경 이미지
	for _, m := range bgURLRe.FindAllStringSubmatch(doc, -1) {
		add(m[1])
	}
	// 4) 본문에 적힌 이미지 주소(스크립트 데이터 등)
	for _, m := range rawImgRe.FindAllString(doc, -1) {
		add(m)
	}
	return out
}

func attr(tag, name string) string {
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		if strings.EqualFold(m[1], name) {
			for _, v := range m[2:] {
				if v != "" {
					return v
				}
			}
		}
	}
	return ""
}

// largestSrcset은 srcset에서 가장 큰 너비(w) 또는 배율(x) 이미지를 고릅니다.
func largestSrcset(srcset string) string {
	best, bestScore := "", -1.0
	for _, part := range strings.Split(srcset, ",") {
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		score := 1.0
		if len(fields) > 1 {
			d := fields[1]
			if strings.HasSuffix(d, "w") {
				if n, err := strconv.ParseFloat(strings.TrimSuffix(d, "w"), 64); err == nil {
					score = n
				}
			} else if strings.HasSuffix(d, "x") {
				if n, err := strconv.ParseFloat(strings.TrimSuffix(d, "x"), 64); err == nil {
					score = n * 1000
				}
			}
		}
		if score > bestScore {
			best, bestScore = fields[0], score
		}
	}
	return best
}

func isLikelyIcon(u *url.URL) bool {
	p := strings.ToLower(u.Path)
	if strings.HasSuffix(p, ".svg") || strings.HasSuffix(p, ".ico") {
		return true
	}
	for _, word := range []string{"favicon", "logo", "icon", "sprite", "blank", "placeholder", "loading"} {
		if strings.Contains(p, word) {
			return true
		}
	}
	return false
}

// enlargeCandidates는 네이버 등 이미지 서버의 크기 파라미터를 키운 주소를
// 먼저 시도하고, 실패하면 원래 주소를 쓰도록 후보 목록을 만듭니다.
func enlargeCandidates(raw string) []string {
	cands := []string{}
	big := raw
	big = naverTypeW.ReplaceAllString(big, "${1}w2000")
	big = naverTypeF.ReplaceAllString(big, "${1}w2000")
	if strings.Contains(big, "pstatic.net") {
		big = sizeParam.ReplaceAllString(big, "${1}2000")
	}
	if big != raw {
		cands = append(cands, big)
	}
	cands = append(cands, raw)
	return cands
}

func downloadAll(images []string, dir, referer string) (saved, skipped, failed int) {
	type result struct {
		idx  int
		data []byte
		ext  string
		err  error
	}
	jobs := make(chan int)
	results := make(chan result)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				data, ext, err := downloadOne(images[idx], referer)
				results <- result{idx, data, ext, err}
			}
		}()
	}
	go func() {
		for i := range images {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	// 순서대로 저장하기 위해 결과를 모았다가 번호순으로 씁니다.
	got := map[int]result{}
	for r := range results {
		got[r.idx] = r
	}
	idxs := make([]int, 0, len(got))
	for i := range got {
		idxs = append(idxs, i)
	}
	sort.Ints(idxs)
	num := 0
	for _, i := range idxs {
		r := got[i]
		if r.err != nil {
			failed++
			continue
		}
		if len(r.data) < 2048 { // 2KB 미만은 아이콘 등으로 보고 제외
			skipped++
			continue
		}
		num++
		name := fmt.Sprintf("%03d%s", num, r.ext)
		if err := os.WriteFile(filepath.Join(dir, name), r.data, 0o644); err != nil {
			failed++
			continue
		}
		saved++
		fmt.Printf("  저장 %s (%dKB)\n", name, len(r.data)/1024)
	}
	return saved, skipped, failed
}

func downloadOne(raw, referer string) ([]byte, string, error) {
	var lastErr error
	for _, cand := range enlargeCandidates(raw) {
		data, finalURL, err := fetch(cand, referer)
		if err != nil {
			lastErr = err
			continue
		}
		if len(data) == 0 {
			lastErr = fmt.Errorf("빈 파일")
			continue
		}
		return data, extOf(cand, finalURL), nil
	}
	return nil, "", lastErr
}

func extOf(raw string, finalURL *url.URL) string {
	p := raw
	if finalURL != nil {
		p = finalURL.Path
	} else if u, err := url.Parse(raw); err == nil {
		p = u.Path
	}
	switch strings.ToLower(path.Ext(p)) {
	case ".jpg", ".jpeg":
		return ".jpg"
	case ".png":
		return ".png"
	case ".webp":
		return ".webp"
	case ".gif":
		return ".gif"
	default:
		return ".jpg"
	}
}
