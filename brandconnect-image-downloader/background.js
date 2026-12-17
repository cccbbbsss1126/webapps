// 백그라운드 서비스 워커 자리입니다.
// 다운로드와 이미지 수집은 팝업에서 처리합니다.
chrome.runtime.onInstalled.addListener(() => {
  console.log('브랜드커넥트 이미지 일괄 다운로더가 설치됐습니다.');
});
