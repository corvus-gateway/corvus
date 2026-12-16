// Texts for assistive technology (chart summaries, names of icon-only controls) — Korean
// source strings.
export const koA11y = {
  chartSummary: "{title} 차트, {from}부터 {to}까지.",
  chartSeries: "{name}: 최근 {last}, 최고 {max}",
  chartKeysHint: "왼쪽·오른쪽 화살표 키로 시점별 값을 읽을 수 있습니다.",
  removeItem: "{name} 제거",
  notValid: "올바르지 않은 값",
  actionsFor: "{name} 작업",
  userMenuOf: "사용자 메뉴: {name}",
  mfaQrAlt: "인증 앱으로 스캔할 QR 코드",
  stepDone: "완료",
  codeDigit: "{n}번째 자리 (총 6자리)",
};

export type A11yKey = keyof typeof koA11y;
