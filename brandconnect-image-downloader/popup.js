// 현재 페이지에서 이미지 수집 (팝업에서 scripting으로 주입해 실행)
function collectImages() {
  function upgradeNaverUrl(url) {
    try {
      const u = new URL(url, location.href);
      // 네이버 이미지 CDN 크기 파라미터를 크게
      ['type', 'w', 'h', 'width', 'height'].forEach((k) => {
        if (u.searchParams.has(k)) {
          if (k === 'type') u.searchParams.set(k, 'w2000');
          else u.searchParams.set(k, '2000');
        }
      });
      // 경로 속 _숫자x숫자 패턴을 크게
      u.pathname = u.pathname.replace(/_\d+x\d+(?=\.)/, '_2000x2000');
      return u.href;
    } catch (e) { return url; }
  }
  function bestFromSrcset(srcset) {
    if (!srcset) return null;
    let best = null, bestW = -1;
    srcset.split(',').forEach((part) => {
      const bits = part.trim().split(/\s+/);
      const url = bits[0];
      const w = bits[1] && bits[1].endsWith('w') ? parseInt(bits[1], 10) : 0;
      if (url && w >= bestW) { bestW = w; best = url; }
    });
    return best;
  }
  const seen = new Set();
  const results = [];
  document.querySelectorAll('img').forEach((img) => {
    const candidates = [
      bestFromSrcset(img.getAttribute('srcset')),
      img.getAttribute('data-src'),
      img.getAttribute('data-original'),
      img.getAttribute('data-lazy-src'),
      img.currentSrc,
      img.src
    ].filter(Boolean);
    if (!candidates.length) return;
    let url;
    try { url = new URL(candidates[0], location.href).href; } catch (e) { return; }
    if (!/^https?:/.test(url)) return;
    const upgraded = upgradeNaverUrl(url);
    if (seen.has(upgraded)) return;
    seen.add(upgraded);
    const w = img.naturalWidth || img.width || 0;
    const h = img.naturalHeight || img.height || 0;
    const isSmall = (w > 0 && w < 200) || (h > 0 && h < 200) ||
      /logo|icon|sprite|btn|badge/i.test(url);
    results.push({ url: upgraded, thumb: url, width: w, height: h, alt: img.alt || '', isSmall });
  });
  // 배경 이미지(CSS)도 수집
  document.querySelectorAll('*').forEach((el) => {
    const bg = getComputedStyle(el).backgroundImage;
    const m = bg && bg.match(/url\(["']?(.*?)["']?\)/);
    if (!m || !m[1] || !/^https?:/.test(m[1])) return;
    const upgraded = upgradeNaverUrl(m[1]);
    if (seen.has(upgraded)) return;
    seen.add(upgraded);
    results.push({ url: upgraded, thumb: m[1], width: 0, height: 0, alt: '', isSmall: /logo|icon|sprite/i.test(m[1]) });
  });
  // 큰 이미지 먼저
  results.sort((a, b) => (b.width * b.height) - (a.width * a.height));
  return results;
}

let images = [];
const $ = (id) => document.getElementById(id);

function updateCount() {
  const checked = document.querySelectorAll('.item input:checked').length;
  $('countText').textContent = checked + '개 선택 / 전체 ' + images.length + '개';
  $('downloadBtn').disabled = checked === 0;
}

function render() {
  const list = $('list');
  list.innerHTML = '';
  images.forEach((img, i) => {
    const div = document.createElement('div');
    div.className = 'item';
    const sizeText = img.width ? img.width + '×' + img.height : '크기 모름';
    div.innerHTML =
      '<img src="' + img.thumb + '" alt="">' +
      '<label><input type="checkbox" data-i="' + i + '"' + (img.isSmall ? '' : ' checked') + '> 저장하기</label>' +
      '<div class="meta">' + sizeText + (img.isSmall ? ' <span class="small-badge">작은 이미지</span>' : '') + '</div>';
    list.appendChild(div);
  });
  list.querySelectorAll('input').forEach((cb) => cb.addEventListener('change', updateCount));
  $('toolbar').hidden = images.length === 0;
  $('downloadBtn').hidden = images.length === 0;
  updateCount();
}

$('findBtn').addEventListener('click', async () => {
  $('status').textContent = '이미지를 찾는 중입니다…';
  try {
    const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
    const [result] = await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      func: collectImages
    });
    images = (result && result.result) || [];
    render();
    $('status').textContent = images.length
      ? '이미지 ' + images.length + '개를 찾았습니다. 작은 이미지는 기본으로 제외했습니다.'
      : '이미지를 찾지 못했습니다. 상품 페이지에서 다시 눌러 주세요.';
  } catch (e) {
    $('status').textContent = '이 페이지에서는 이미지를 찾을 수 없습니다. 상품 페이지를 열고 다시 눌러 주세요.';
  }
});

$('selectAllBtn').addEventListener('click', () => {
  document.querySelectorAll('.item input').forEach((cb) => { cb.checked = true; });
  updateCount();
});
$('selectNoneBtn').addEventListener('click', () => {
  document.querySelectorAll('.item input').forEach((cb) => { cb.checked = false; });
  updateCount();
});

$('downloadBtn').addEventListener('click', async () => {
  const selected = [...document.querySelectorAll('.item input:checked')]
    .map((cb) => images[Number(cb.dataset.i)]);
  if (!selected.length) return;
  $('status').textContent = selected.length + '개를 저장하는 중입니다…';
  let ok = 0;
  for (let i = 0; i < selected.length; i++) {
    const url = selected[i].url;
    const extMatch = url.split('?')[0].match(/\.(jpe?g|png|webp|gif)$/i);
    const ext = extMatch ? extMatch[1].toLowerCase() : 'jpg';
    const filename = 'brandconnect-images/image-' + String(i + 1).padStart(2, '0') + '.' + ext;
    try {
      await chrome.downloads.download({ url, filename, conflictAction: 'uniquify' });
      ok++;
    } catch (e) { /* 실패한 이미지는 건너뜀 */ }
  }
  $('status').textContent = ok + '개를 다운로드 폴더의 brandconnect-images 폴더에 저장했습니다.';
});
