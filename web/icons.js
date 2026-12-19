// Original monochrome line icons for the desktop controls.
const shapes = {
  menu: 'M3 4h18v16H3z M9 4v16',
  search: 'M17 10.5a6.5 6.5 0 1 1-13 0 6.5 6.5 0 1 1 13 0ZM16 16l5 5',
  pin: 'm14 3 7 7-3 1-4 4v4l-9-9h4l4-4z M9.5 14.5 4 20',
  mini: 'M3 4h18v16H3z M12 12h7v6h-7z M6 7l3 3M6 10h3V7',
  full: 'M10 4H4v6 M14 4h6v6 M4 14v6h6 M20 14v6h-6',
  moon: 'M20.8 14.7A9 9 0 0 1 9.3 3.2a9.2 9.2 0 1 0 11.5 11.5Z',
  sun: 'M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0ZM12 2v2 M12 20v2 M2 12h2 M20 12h2 M5 5l1.5 1.5 M17.5 17.5 19 19 M5 19l1.5-1.5 M17.5 6.5 19 5',
  system: 'M3 4h18v13H3z M8 21h8 M12 17v4',
  user: 'M16 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0ZM4 21v-2a8 5 0 0 1 16 0v2',
  star: 'm12 2 3 6.5 7 1-5 5 1.2 7L12 18l-6.2 3.5 1.2-7-5-5 7-1Z',
  history: 'M3 4v6h6 M3 10a9 9 0 1 1 2 8 M12 7v5l3 2',
  close: 'M6 6l12 12 M6 18 18 6',
  gear: 'M9 4l1-2h4l1 2 2 1 2-.3 2 3.5-1.4 1.5v4.6l1.4 1.5-2 3.5-2-.3-2 1-1 2h-4l-1-2-2-1-2 .3-2-3.5 1.4-1.5V9.7L3 8.2l2-3.5L7 5Z M15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0',
  arrow: 'M5 12h14m-6-6 6 6-6 6',
  back: 'M19 12H5m6-6-6 6 6 6',
  scan: 'M3 9V3h6 M15 3h6v6 M21 15v6h-6 M3 15v6h6 M3 12h18 M8 8h2m4 8h2',
  key: 'M11 14a5.2 5.2 0 1 1-2-2L19 2l3 3-3 3-2-1-1 3-2 1Z M6 17h.1',
  chevron: 'M9 6l6 6-6 6',
  refresh: 'M20 10a8 8 0 1 0-2 7 M20 4v6h-6',
  copy: 'M9 9h11v12H9z M15 6V3H4v12h2',
  shield: 'M12 2 3 6v6q0 5 9 10 9-5 9-10V6Z M8 12l3 3 5-6',
  tank: 'm12 2 8 3v7q0 5-8 10-8-5-8-10V5z M8 8h8',
  dps: 'M5 6l2-3 2 3v14H5z M12 6l2-3 2 3v14h-4z M5 16h4m3 0h4 M19 7v13',
  healer: 'M9 3h6v6h6v6h-6v6H9v-6H3V9h6z',
  edit: 'M4 16 17 3l4 4L8 20l-5 1z M14 6l4 4',
  exit: 'M10 4H4v16h6 M10 12h11 M16 7l5 5-5 5',
  hide: 'M5 12h14',
  maximize: 'M5 5h14v14H5z',
  restore: 'M5 8h11v11H5z M8 8V5h11v11h-3',
  grip: 'M8 5h.1 M8 12h.1 M8 19h.1 M15 5h.1 M15 12h.1 M15 19h.1',
  check: 'M4 12l5 5L20 6',
  trophy: 'M6 4h12v5a6 6 0 0 1-12 0z M6 6H2q0 7 6 7 M18 6h4q0 7-6 7 M12 15v5 M8 21h8',
  lock: 'M5 10h14v11H5z M8 10V7a4 4 0 0 1 8 0v3',
  clear: 'M4 6h16 M9 6V3h6v3 M6 6l1 15h10l1-15 M10 10v7m4-7v7',
  list: 'M8 6h13 M8 12h13 M8 18h13 M3 6h.1M3 12h.1M3 18h.1',
  external: 'M13 4h7v7M20 4 10 14 M9 5H4v15h15v-5',
  alert: 'M12 3 21 19H3Z M12 9v4 M12 16.5h.01',
  sort: 'M8 9l4-4 4 4 M16 15l-4 4-4-4',
  resizeGrip: 'M19 9 9 19 M19 15 15 19',
}

export const icon = (key, size = 18) =>
  '<svg aria-hidden="true" width="' +
  size +
  '" height="' +
  size +
  '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="' +
  (key === 'grip' ? 3 : 1.8) +
  '" stroke-linecap="round" stroke-linejoin="round"><path d="' +
  (shapes[key] || '') +
  '"/></svg>'

// Vector rank emblems scaled cleanly across 100%-300% DPI without bitmap artifacts.
const tierMark = {
  unranked: '<path d="M12 20h12" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" opacity=".7"/>',
  bronze: '<path d="M11 16.5 18 22.5 25 16.5" stroke="#fff" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>',
  silver: '<path d="M11 14.5 18 20.5 25 14.5 M12.5 21 18 25.5 23.5 21" stroke="#fff" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>',
  gold: '<path d="M18 11.5 23.5 19.5 18 27.5 12.5 19.5Z" fill="#fff" opacity=".92"/><path d="M8.5 15.5 12 19.5 8.5 23.5 M27.5 15.5 24 19.5 27.5 23.5" stroke="#fff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" opacity=".82"/>',
  platinum: '<path d="M18 10.5 24.5 19.5 18 28.5 11.5 19.5Z" fill="none" stroke="#fff" stroke-width="2.1"/><path d="M18 14.5 21.5 19.5 18 24.5 14.5 19.5Z" fill="#fff" opacity=".9"/>',
  emerald: '<path d="M18 9.5 25 15.5 22.5 26 18 29.5 13.5 26 11 15.5Z" fill="#fff" opacity=".24" stroke="#fff" stroke-width="1.9" stroke-linejoin="round"/><path d="M18 13.5 21.5 19.5 18 25.5 14.5 19.5Z" fill="#fff"/>',
  diamond: '<path d="M18 9 25.5 18.5 18 29.5 10.5 18.5Z" fill="#fff" opacity=".25" stroke="#fff" stroke-width="1.9" stroke-linejoin="round"/><path d="M18 9v20.5 M10.5 18.5h15" stroke="#fff" stroke-width="1.4" opacity=".82"/>',
  master: '<path d="M18 8.5 20.4 15.6 27.5 18 20.4 20.4 18 27.5 15.6 20.4 8.5 18 15.6 15.6Z" fill="#fff" opacity=".95"/><path d="M11 11.5 18 7 25 11.5" stroke="#fff" stroke-width="1.6" stroke-linecap="round" opacity=".78"/>',
  grandmaster: '<path d="M18 7.5 20.8 15 28 18 20.8 21 18 28.5 15.2 21 8 18 15.2 15Z" fill="#fff"/><path d="M9.5 12 18 6.5 26.5 12 M10.5 25.5 18 31 25.5 25.5" stroke="#fff" stroke-width="1.7" stroke-linecap="round" opacity=".82"/>',
  champion: '<path d="M18 7 21 14.8 28.5 17.8 21 20.8 18 28.5 15 20.8 7.5 17.8 15 14.8Z" fill="#fff"/><circle cx="18" cy="17.8" r="2.2" fill="currentColor"/><path d="M8.5 11.5 18 5.5 27.5 11.5 M9.5 26 18 32 26.5 26" stroke="#fff" stroke-width="1.8" stroke-linecap="round"/>',
}

export function rankEmblem(tier = 'unranked') {
  const key = tierMark[tier] ? tier : 'unranked'
  if (key === 'unranked') {
    return (
      '<svg class="emblemSvg" aria-hidden="true" viewBox="0 0 36 40" fill="none">' +
      '<path d="M18 2.5 32.5 9.5 30 28.5 18 37.5 6 28.5 3.5 9.5Z" fill="currentColor" fill-opacity=".14" stroke="currentColor" stroke-width="1.8" stroke-dasharray="3.2 2.4" stroke-linejoin="round"/>' +
      tierMark.unranked +
      '</svg>'
    )
  }
  return (
    '<svg class="emblemSvg" aria-hidden="true" viewBox="0 0 36 40" fill="none">' +
    '<path d="M18 2 33 9.2 30.4 28.6 18 38 5.6 28.6 3 9.2Z" fill="currentColor"/>' +
    '<path d="M18 2 33 9.2 30.4 28.6 18 38Z" fill="#0d1d39" opacity=".18"/>' +
    '<path d="M18 4.4 30.6 10.5 28.4 27.2 18 35.2 7.6 27.2 5.4 10.5Z" stroke="#fff" stroke-opacity=".35" stroke-width="1.15" stroke-linejoin="round"/>' +
    tierMark[key] +
    '</svg>'
  )
}
