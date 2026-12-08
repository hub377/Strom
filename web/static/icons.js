/* Strom — inline SVG icon sprite (no external assets).
 * File-type icons are prefixed ft-, UI line icons i-. Injected once at startup
 * so rows can reference them cheaply with <use href="#...">. */
(function () {
  'use strict';
  const PAGE = 'M4 1.5h5.5l3 3V14a.5.5 0 0 1-.5.5H4a.5.5 0 0 1-.5-.5V2a.5.5 0 0 1 .5-.5z';
  const FOLD = 'M9.5 1.5V4a.5.5 0 0 0 .5.5h2.5';
  const page = (extra = '') =>
    `<path d="${PAGE}" fill="var(--pg)" stroke="var(--pg-stroke)" stroke-linejoin="round"/>` +
    `<path d="${FOLD}" fill="var(--pg-fold)" stroke="var(--pg-stroke)" stroke-linejoin="round"/>` + extra;

  const FOLDER =
    '<path d="M1 3.6C1 2.72 1.72 2 2.6 2h3.2c.42 0 .83.17 1.13.47L8.05 3.6h5.35c.88 0 1.6.72 1.6 1.6v7.2c0 .88-.72 1.6-1.6 1.6H2.6C1.72 14 1 13.28 1 12.4z" fill="url(#g-folder-back)"/>' +
    '<path d="M1 6.4c0-.88.72-1.6 1.6-1.6h10.8c.88 0 1.6.72 1.6 1.6v6c0 .88-.72 1.6-1.6 1.6H2.6C1.72 14 1 13.28 1 12.4z" fill="url(#g-folder-front)"/>' +
    '<path d="M2.6 5.3h10.8" stroke="#FFE7A3" stroke-opacity=".9" stroke-width=".7"/>';

  const ft = {
    'ft-folder': FOLDER,
    'ft-file': page(),
    'ft-text': page('<path d="M5.6 7.5h4.8M5.6 9.5h4.8M5.6 11.5h3" stroke="#8B9099" stroke-linecap="round"/>'),
    'ft-code': page('<path d="M6.6 7.6 5 9.6l1.6 2M9.4 7.6l1.6 2-1.6 2" fill="none" stroke="#0F9384" stroke-width="1.15" stroke-linecap="round" stroke-linejoin="round"/>'),
    'ft-pdf': page('<rect x="1.6" y="8.2" width="8.6" height="5" rx="1.1" fill="#E0362C"/>' +
      '<text x="5.9" y="11.95" text-anchor="middle" font-family="-apple-system,BlinkMacSystemFont,Segoe UI,Helvetica,Arial,sans-serif" font-size="3.7" font-weight="800" fill="#fff" letter-spacing=".1">PDF</text>'),
    'ft-image': page('<rect x="5" y="7" width="6.2" height="5.6" rx=".9" fill="url(#g-img-sky)"/>' +
      '<path d="M5 11.4 7 8.9l1.5 1.7.9-1 1.8 2.2v.1a.7.7 0 0 1-.7.7H5.9a.9.9 0 0 1-.9-.9z" fill="#34B26A"/>' +
      '<circle cx="9.6" cy="8.5" r=".85" fill="#FFD54A"/>'),
    'ft-audio': page('<circle cx="7.1" cy="11.5" r="1.35" fill="#E2457A"/><path d="M8.35 11.5V7.3l2.4-.75v1.3l-2.4.75" fill="none" stroke="#E2457A" stroke-width="1.1" stroke-linejoin="round"/>'),
    'ft-video': page('<rect x="4.9" y="7.4" width="6.4" height="5" rx="1.1" fill="#6E55D3"/><path d="M7.4 8.75v2.3l1.95-1.15z" fill="#fff"/>'),
    'ft-archive': page('<path d="M7.5 1.5h1v1h-1zM8.5 2.5h1v1h-1zM7.5 3.5h1v1h-1zM8.5 4.5h1v1h-1zM7.5 5.5h1v1h-1zM8.5 6.5h1v1h-1z" fill="#C98A0B"/><rect x="7" y="8" width="3" height="3.8" rx=".7" fill="#E3A21A"/><rect x="7.9" y="9.6" width="1.2" height="1.2" rx=".3" fill="#fff"/>'),
    'ft-doc': page('<path d="M5.6 7.5h4.8M5.6 9.5h4.8M5.6 11.5h4.8" stroke="#2B6BD6" stroke-width="1.1" stroke-linecap="round"/>'),
    'ft-sheet': page('<rect x="5.5" y="7.5" width="5" height="5" rx=".5" fill="#E6F4EA" stroke="#1E8E3E"/><path d="M5.5 10h5M8 7.5v5" stroke="#1E8E3E"/>'),
    'ft-slides': page('<rect x="5" y="7.5" width="6" height="4.2" rx=".6" fill="#FBE3D6" stroke="#D9531E"/><path d="M8 11.7v1.3M6.8 13h2.4" stroke="#D9531E" stroke-linecap="round"/>'),
    'ft-font': page('<path d="M6 12 8 7l2 5M6.8 10.3h2.4" fill="none" stroke="#5F6B7A" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"/>'),
    'ft-exec': page('<path d="M5.6 8.2 7.2 9.7 5.6 11.2M8.2 11.4h2.2" fill="none" stroke="#3C4450" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"/>'),
    'ft-disk-image': page('<circle cx="8" cy="10" r="2.6" fill="#DCE1E8" stroke="#7D8794"/><circle cx="8" cy="10" r=".8" fill="#7D8794"/>'),
    'ft-app': '<rect x="1.5" y="1.5" width="13" height="13" rx="3.2" fill="url(#g-app)"/><rect x="1.5" y="1.5" width="13" height="13" rx="3.2" fill="none" stroke="#0B57C9" stroke-opacity=".35"/>' +
      '<path d="M5.6 11.4 8 4.6l2.4 6.8M6.45 9.1h3.1" fill="none" stroke="#fff" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round"/>',
    'ft-package': '<path d="M8 1.6 13.8 4.4v7.2L8 14.4 2.2 11.6V4.4z" fill="#E2B36A" stroke="#A9772B" stroke-linejoin="round"/><path d="M2.4 4.5 8 7.2l5.6-2.7M8 7.2v7" fill="none" stroke="#A9772B" stroke-linejoin="round"/><path d="M5 3.1l5.6 2.8" stroke="#F6D9A6" stroke-width="1.1"/>',
    'ft-link': '<rect x=".5" y="9.5" width="6" height="6" rx="1.2" fill="var(--pg)" stroke="var(--pg-stroke)"/><path d="M2.2 13.8 4.6 11.4M3 11.3h1.7V13" fill="none" stroke="#1A73E8" stroke-width="1.1" stroke-linecap="round" stroke-linejoin="round"/>',
    // places
    'ft-desktop': '<rect x="1.5" y="2.5" width="13" height="9" rx="1.6" fill="#2F6FD6"/><rect x="2.6" y="3.6" width="10.8" height="6.8" rx=".8" fill="url(#g-screen)"/><path d="M8 11.5v2.4M5.6 14h4.8" stroke="#6B7480" stroke-width="1.2" stroke-linecap="round"/>',
    'ft-documents': '<path d="' + PAGE + '" fill="#E9F0FB" stroke="#4E78B8" stroke-linejoin="round"/><path d="' + FOLD + '" fill="#D2E0F5" stroke="#4E78B8" stroke-linejoin="round"/><path d="M5.6 7.5h4.8M5.6 9.5h4.8M5.6 11.5h3" stroke="#4E78B8" stroke-linecap="round"/>',
    'ft-downloads': '<circle cx="8" cy="8" r="6.5" fill="#18A05E"/><path d="M8 4.4v6.1M5.4 8 8 10.6 10.6 8" fill="none" stroke="#fff" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/>',
    'ft-pictures': '<rect x="1.5" y="2.5" width="13" height="11" rx="2" fill="url(#g-pic)"/><path d="M1.5 11.2 5.3 7l2.6 2.9 1.6-1.7 5 4.6v-.3.5a1.5 1.5 0 0 1-1.5 1.5H3a1.5 1.5 0 0 1-1.5-1.5z" fill="#2FB36A"/><circle cx="10.9" cy="5.6" r="1.3" fill="#FFD54A"/>',
    'ft-music': '<circle cx="8" cy="8" r="6.5" fill="#F07F2E"/><circle cx="6.9" cy="10.6" r="1.35" fill="#fff"/><path d="M8.15 10.6V5.2l2.6-.8v1.5l-2.6.8" fill="none" stroke="#fff" stroke-width="1.15" stroke-linejoin="round"/>',
    'ft-movies': '<rect x="1.5" y="2.5" width="13" height="11" rx="2.2" fill="#7A4FD6"/><path d="M6.6 5.6v4.8l4-2.4z" fill="#fff"/>',
    'ft-home': '<path d="M2 7.3 8 2.2l6 5.1V13.6a.9.9 0 0 1-.9.9H2.9a.9.9 0 0 1-.9-.9z" fill="url(#g-home)"/><path d="M1.2 7.8 8 2l6.8 5.8" fill="none" stroke="#1F5BB8" stroke-width="1.2" stroke-linecap="round" stroke-linejoin="round"/><rect x="6.6" y="9.6" width="2.8" height="4.9" rx=".5" fill="#fff" fill-opacity=".9"/>',
    'ft-disk': '<rect x="1.5" y="4" width="13" height="8" rx="2" fill="url(#g-disk)" stroke="#87909C"/><path d="M3.6 9.6h5.2" stroke="#87909C" stroke-linecap="round"/><circle cx="12" cy="9.6" r=".95" fill="#2FC86A"/>',
    'ft-volume': '<rect x="1.5" y="4" width="13" height="8" rx="2" fill="url(#g-vol)" stroke="#5E7FA8"/><path d="M3.6 9.6h5.2" stroke="#5E7FA8" stroke-linecap="round"/><circle cx="12" cy="9.6" r=".95" fill="#4C9BFF"/>',
    'ft-arcbadge': '<circle cx="11" cy="11" r="4.8" fill="#E3A21A" stroke="var(--content)" stroke-width="1.2"/><path d="M9.1 11h3.6M11.3 9.4l1.6 1.6-1.6 1.6" fill="none" stroke="#fff" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round"/>',
    'ft-icloud': '<path d="M4.4 12.6a3 3 0 0 1-.4-6 4.1 4.1 0 0 1 7.9-.9 2.9 2.9 0 0 1 .5 5.8 3 3 0 0 1-.5 1.1z" fill="#4FA3F7" stroke="#2A7FD9" stroke-width=".8"/>',
    // generic cloud storage provider (OneDrive, Google Drive, Dropbox, … in ~/Library/CloudStorage)
    'ft-cloud': '<path d="M4.4 12.6a3 3 0 0 1-.4-6 4.1 4.1 0 0 1 7.9-.9 2.9 2.9 0 0 1 .5 5.8 3 3 0 0 1-.5 1.1z" fill="#E4EDF8" stroke="#6F8FB6" stroke-width=".9"/>',
    'ft-airdrop': '<circle cx="8" cy="8" r="6.5" fill="#2E8FF0"/><path d="M5 10.6a4 4 0 1 1 6 0M6.6 9.2a1.9 1.9 0 1 1 2.8 0" fill="none" stroke="#fff" stroke-width="1.1" stroke-linecap="round"/>',
    'ft-recents': '<circle cx="8" cy="8" r="6.5" fill="#8E8E93"/><path d="M8 4.4V8l2.4 1.6" fill="none" stroke="#fff" stroke-width="1.3" stroke-linecap="round"/>',
    'ft-tag': '<path d="M2 2h5.6l6.6 6.6-5.6 5.6L2 7.6z" fill="#F3B53F" stroke="#C98A0B" stroke-linejoin="round"/><circle cx="5" cy="5" r="1.1" fill="#fff"/>',
    'ft-network': '<circle cx="8" cy="8" r="6.5" fill="#6E8BAF"/><path d="M1.5 8h13M8 1.5c2 2 2 11 0 13M8 1.5c-2 2-2 11 0 13" fill="none" stroke="#fff" stroke-width=".9"/>',
    'ft-search': '<circle cx="7" cy="7" r="4.6" fill="#EAF2FD" stroke="#2F6FD6" stroke-width="1.3"/><path d="m10.4 10.4 3.6 3.6" stroke="#2F6FD6" stroke-width="1.6" stroke-linecap="round"/>',
    'ft-smart': '<path d="M1 3.6C1 2.72 1.72 2 2.6 2h3.2c.42 0 .83.17 1.13.47L8.05 3.6h5.35c.88 0 1.6.72 1.6 1.6v7.2c0 .88-.72 1.6-1.6 1.6H2.6C1.72 14 1 13.28 1 12.4z" fill="#8F7AD8"/><path d="M1 6.4c0-.88.72-1.6 1.6-1.6h10.8c.88 0 1.6.72 1.6 1.6v6c0 .88-.72 1.6-1.6 1.6H2.6C1.72 14 1 13.28 1 12.4z" fill="#A893EC"/><circle cx="7.6" cy="9.2" r="2" fill="none" stroke="#fff" stroke-width="1.2"/><path d="m9.1 10.7 1.6 1.6" stroke="#fff" stroke-width="1.3" stroke-linecap="round"/>',
    'ft-workspace': '<rect x="1.5" y="4.5" width="13" height="9.5" rx="1.6" fill="#5C9DF5"/><path d="M1.5 6.1c0-.88.72-1.6 1.6-1.6h1.6V2.8c0-.44.36-.8.8-.8h3.2c.44 0 .8.36.8.8v1.7" fill="none" stroke="#2E6FD8" stroke-width="1.1"/><path d="M1.5 7.4h13" stroke="#fff" stroke-opacity=".75" stroke-width=".9"/><rect x="4" y="9" width="3.2" height="2.6" rx=".5" fill="#fff" fill-opacity=".9"/><rect x="8.8" y="9" width="3.2" height="2.6" rx=".5" fill="#fff" fill-opacity=".6"/>'
  };

  // UI line icons (stroke = currentColor)
  const L = (d, extra = '') => `<g fill="none" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round"><path d="${d}"/>${extra}</g>`;
  const ui = {
    'i-back': L('M13 8H3.2M7.4 3.6 3 8l4.4 4.4'),
    'i-forward': L('M3 8h9.8M8.6 3.6 13 8l-4.4 4.4'),
    'i-up': L('M8 13.2V3.2M3.6 7.4 8 3l4.4 4.4'),
    'i-refresh': L('M13.2 8.6A5.3 5.3 0 1 1 11.6 4M12.2 1.9v2.6H9.6'),
    'i-chev-right': L('M6.2 3.8 10.4 8l-4.2 4.2'),
    'i-chev-down': L('M3.8 6.2 8 10.4l4.2-4.2'),
    'i-chev-left2': L('M8.2 4 4.2 8l4 4M12.2 4l-4 4 4 4'),
    'i-search': L('M11.9 11.9 14.5 14.5', '<circle cx="7.2" cy="7.2" r="5"/>'),
    'i-close': L('M4 4l8 8M12 4l-8 8'),
    'i-new-folder': FOLDER.replace(/url\(#g-folder-(back|front)\)/g, (m, w) => `url(#g-folder-${w})`) +
      '<circle cx="12" cy="12" r="3.6" fill="var(--accent)" stroke="var(--cmd-bg)" stroke-width="1"/><path d="M12 10.3v3.4M10.3 12h3.4" stroke="#fff" stroke-width="1.2" stroke-linecap="round"/>',
    'i-new-file': page() + '<circle cx="12" cy="12" r="3.6" fill="var(--accent)" stroke="var(--cmd-bg)" stroke-width="1"/><path d="M12 10.3v3.4M10.3 12h3.4" stroke="#fff" stroke-width="1.2" stroke-linecap="round"/>',
    'i-cut': L('M6.2 10.1 12.4 2M9.8 10.1 3.6 2', '<circle cx="4.6" cy="12.2" r="2.1"/><circle cx="11.4" cy="12.2" r="2.1"/>'),
    'i-copy': L('M3.6 10.4h-.3A1.3 1.3 0 0 1 2 9.1V3.3A1.3 1.3 0 0 1 3.3 2h5.8a1.3 1.3 0 0 1 1.3 1.3v.3', '<rect x="5.6" y="5.6" width="8.4" height="8.4" rx="1.4"/>'),
    'i-paste': L('M5.6 3H4.3A1.3 1.3 0 0 0 3 4.3v8.4A1.3 1.3 0 0 0 4.3 14h7.4a1.3 1.3 0 0 0 1.3-1.3V4.3A1.3 1.3 0 0 0 11.7 3h-1.3', '<rect x="5.6" y="1.8" width="4.8" height="2.6" rx=".8"/><path d="M5.8 8h4.4M5.8 10.6h3"/>'),
    'i-rename': L('M7 4.5H3a1.5 1.5 0 0 0-1.5 1.5v4A1.5 1.5 0 0 0 3 11.5h4M11 4.5h2A1.5 1.5 0 0 1 14.5 6v4a1.5 1.5 0 0 1-1.5 1.5h-2M9 2.5v11M7.6 2.5h2.8M7.6 13.5h2.8'),
    'i-trash': L('M2.6 4.2h10.8M6.2 4.2V2.9a.9.9 0 0 1 .9-.9h1.8a.9.9 0 0 1 .9.9v1.3M4 4.2l.65 8.7A1.4 1.4 0 0 0 6.05 14.2h3.9a1.4 1.4 0 0 0 1.4-1.3L12 4.2M6.7 6.8v4.6M9.3 6.8v4.6'),
    'i-sort': L('M5 2.6v10.8M2.6 11 5 13.4 7.4 11M11 13.4V2.6M8.6 5 11 2.6 13.4 5'),
    'i-eye': L('M1.6 8S4 3.6 8 3.6 14.4 8 14.4 8 12 12.4 8 12.4 1.6 8 1.6 8z', '<circle cx="8" cy="8" r="2.1"/>'),
    'i-terminal': L('M4.6 6.2 6.6 8l-2 1.8M8.2 10.2h3.2', '<rect x="1.6" y="2.6" width="12.8" height="10.8" rx="2"/>'),
    'i-finder': L('M8.4 2.4C7.2 5 6.8 7.4 7.1 10H8.6M5.1 6v1.1M10.9 6v1.1M4.9 10.6c1.9 1.4 4.3 1.4 6.2 0', '<rect x="1.8" y="1.8" width="12.4" height="12.4" rx="3"/>'),
    'i-open': L('M9.4 2.4h4.2v4.2M13.6 2.4 7.8 8.2M12 9.4v3.2a1 1 0 0 1-1 1H3.4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h3.2'),
    'i-link': L('M6.9 9.1a2.9 2.9 0 0 0 4.1 0l2.1-2.1a2.9 2.9 0 0 0-4.1-4.1l-.9.9M9.1 6.9a2.9 2.9 0 0 0-4.1 0L2.9 9a2.9 2.9 0 0 0 4.1 4.1l.9-.9'),
    'i-check': L('M3.4 8.4 6.6 11.4 12.6 4.6'),
    'i-plus': L('M8 3v10M3 8h10'),
    'i-pin': L('M9.9 2.1 13.9 6.1M11.9 4.1 9.2 6.8l-3.1-.4-1.5 1.5 3.5 3.5 1.5-1.5-.4-3.1M6.35 9.65 2.6 13.4'),
    'i-unpin': L('M9.9 2.1 13.9 6.1M11.9 4.1 9.2 6.8l-3.1-.4-1.5 1.5 3.5 3.5 1.5-1.5-.4-3.1M6.35 9.65 2.6 13.4M2.2 2.2l11.6 11.6'),
    'i-preview': L('M10 2.6v10.8M11.9 5.4h.9M11.9 7.6h.9', '<rect x="1.6" y="2.6" width="12.8" height="10.8" rx="2"/>'),
    'i-tab': L('M1.8 13.2V5a1.4 1.4 0 0 1 1.4-1.4h3.3l1.3 1.6h5a1.4 1.4 0 0 1 1.4 1.4v6.6M1.8 13.2h12.4M9.6 7.4v3.6M7.8 9.2h3.6'),
    'i-folder-line': L('M1.8 4.2c0-.66.54-1.2 1.2-1.2h3l1.4 1.4H13c.66 0 1.2.54 1.2 1.2v6.2c0 .66-.54 1.2-1.2 1.2H3c-.66 0-1.2-.54-1.2-1.2z'),
    'i-file-line': L('M4 1.8h5.2L12 4.6v9a.6.6 0 0 1-.6.6H4.6a.6.6 0 0 1-.6-.6V2.4a.6.6 0 0 1 .6-.6zM9 1.8v3h3'),
    'i-info': L('M8 7.2v4M8 4.9v.1', '<circle cx="8" cy="8" r="6.2"/>'),
    'i-error': L('M8 4.6v4.2M8 11.1v.1', '<circle cx="8" cy="8" r="6.2"/>'),
    'i-success': L('M5.2 8.3 7.1 10.2 10.9 6', '<circle cx="8" cy="8" r="6.2"/>'),
    'i-warn': L('M8 6v3.2M8 11.3v.1M7.1 2.6 1.9 11.8a1 1 0 0 0 .9 1.5h10.4a1 1 0 0 0 .9-1.5L8.9 2.6a1 1 0 0 0-1.8 0z'),
    'i-undo': L('M5.4 3.4 2.6 6.2 5.4 9M2.8 6.2h6.6a4 4 0 0 1 0 8H7.2'),
    'i-dual': L('M8 2.6v10.8', '<rect x="1.6" y="2.6" width="12.8" height="10.8" rx="2"/>'),
    'i-more': '<g fill="currentColor"><circle cx="3.4" cy="8" r="1.15"/><circle cx="8" cy="8" r="1.15"/><circle cx="12.6" cy="8" r="1.15"/></g>',
    'i-branch': L('M3 2.6v8.8a1.4 1.4 0 0 0 1.4 1.4H7M3 6.4h4M9.2 5.2h4.4M9.2 12.8h4.4', '<rect x="7" y="4" width="2.2" height="2.6" rx=".5"/><rect x="7" y="11.6" width="2.2" height="2.6" rx=".5"/>'),
    'i-sizes': L('M2.6 13.4V9.4M6.2 13.4V6.2M9.8 13.4V3.2M13.4 13.4V7.8'),
    'i-compare': L('M5.6 2.4v11.2M10.4 2.4v11.2M2.4 5.6h3.2M2.4 8h3.2M10.4 8h3.2M10.4 10.4h3.2'),
    'i-duplicates': L('M5.4 5.4V3.2a1 1 0 0 1 1-1h6.4a1 1 0 0 1 1 1v6.4a1 1 0 0 1-1 1h-2.2', '<rect x="2.2" y="5.4" width="8.4" height="8.4" rx="1.2"/><path d="M4.6 9.6h3.6"/>'),
    'i-duplicate': L('M3.6 10.4h-.3A1.3 1.3 0 0 1 2 9.1V3.3A1.3 1.3 0 0 1 3.3 2h5.8a1.3 1.3 0 0 1 1.3 1.3v.3M9.8 7.8v4.4M7.6 10h4.4', '<rect x="5.6" y="5.6" width="8.4" height="8.4" rx="1.4"/>'),
    'i-hash': L('M6.2 2.4 4.8 13.6M11.2 2.4 9.8 13.6M2.6 5.8h11M2.2 10.2h11'),
    'i-bolt': L('M9 1.8 3.4 9h4.2L7 14.2 12.6 7H8.4z'),
    'i-command': L('M6 6h4v4H6zM6 6V4.4A1.6 1.6 0 1 0 4.4 6H6zM10 6V4.4A1.6 1.6 0 1 1 11.6 6H10zM6 10v1.6A1.6 1.6 0 1 1 4.4 10H6zM10 10v1.6a1.6 1.6 0 1 0 1.6-1.6H10z'),
    'i-filter': L('M2.2 3h11.6L9.4 8.4v4.4l-2.8 1.4V8.4z'),
    'i-compress': L('M8 1.8v4.4M6.2 4.6 8 6.4l1.8-1.8M8 14.2V9.8M6.2 11.4 8 9.6l1.8 1.8M2.6 8h10.8'),
    'i-extract': L('M8 2v7.4M5.2 6.8 8 9.6l2.8-2.8M2.6 10.6v1.8a1.6 1.6 0 0 0 1.6 1.6h7.6a1.6 1.6 0 0 0 1.6-1.6v-1.8'),
    'i-archive': L('M2.4 5.2h11.2v7.4a1.4 1.4 0 0 1-1.4 1.4H3.8a1.4 1.4 0 0 1-1.4-1.4zM1.8 2.4h12.4v2.8H1.8zM6.6 8h2.8'),
    'i-template': L('M4 1.8h5.2L12 4.6v9a.6.6 0 0 1-.6.6H4.6a.6.6 0 0 1-.6-.6V2.4a.6.6 0 0 1 .6-.6zM9 1.8v3h3M6 8.4h4M6 10.8h2.6'),
    'i-swap': L('M2.6 5.4h10.2M10.2 2.8l2.6 2.6-2.6 2.6M13.4 10.6H3.2M5.8 8l-2.6 2.6 2.6 2.6'),
    'i-view-details': L('M5.6 4h8.2M5.6 8h8.2M5.6 12h8.2', '<circle cx="2.8" cy="4" r=".6"/><circle cx="2.8" cy="8" r=".6"/><circle cx="2.8" cy="12" r=".6"/>'),
    'i-view-list': L('M2.4 3.6h4.4M2.4 6.6h4.4M2.4 9.6h4.4M2.4 12.6h4.4M9.2 3.6h4.4M9.2 6.6h4.4M9.2 9.6h4.4'),
    'i-view-icons': L('', '<rect x="2" y="2" width="5" height="5" rx="1.2"/><rect x="9" y="2" width="5" height="5" rx="1.2"/><rect x="2" y="9" width="5" height="5" rx="1.2"/><rect x="9" y="9" width="5" height="5" rx="1.2"/>'),
    'i-quicklook': L('M1.6 8S4 3.6 8 3.6 14.4 8 14.4 8 12 12.4 8 12.4 1.6 8 1.6 8z', '<circle cx="8" cy="8" r="2.1"/><path d="M8 8h.01"/>'),
    'i-gear': L('M8 1.8v1.6M8 12.6v1.6M3.6 3.6l1.15 1.15M11.25 11.25l1.15 1.15M1.8 8h1.6M12.6 8h1.6M3.6 12.4l1.15-1.15M11.25 4.75l1.15-1.15', '<circle cx="8" cy="8" r="3.2"/><circle cx="8" cy="8" r="1.1"/>'),
    'i-keyboard': L('M4.2 7h.01M6.7 7h.01M9.3 7h.01M11.8 7h.01M5.2 10h5.6', '<rect x="1.4" y="3.6" width="13.2" height="8.8" rx="1.8"/>'),
    'i-tag': L('M2.2 2.2h5.2l6.4 6.4-5.2 5.2-6.4-6.4z', '<circle cx="5.2" cy="5.2" r="1"/>'),
    'i-pause': L('M5.8 3.6v8.8M10.2 3.6v8.8'),
    'i-play': '<path d="M5 3.2v9.6l7.6-4.8z" fill="currentColor"/>',
    'i-skip': L('M2.6 8.6a5.4 5.4 0 0 1 9.9-2.9M12.8 2.6v3.4H9.4'),
    'i-power': L('M8 1.8v6M4.4 4.2a5.2 5.2 0 1 0 7.2 0'),
    'i-lock': L('M4.8 7V5.2a3.2 3.2 0 0 1 6.4 0V7', '<rect x="3.2" y="7" width="9.6" height="7" rx="1.6"/>'),
    'i-eject': L('M8 2.6 2.8 8.4h10.4z', '<path d="M2.8 12.2h10.4"/>'),
    'i-share': L('M8 1.8v8.2M5 4.6 8 1.8l3 2.8M5.6 6.6H4.2a1 1 0 0 0-1 1v5.6a1 1 0 0 0 1 1h7.6a1 1 0 0 0 1-1V7.6a1 1 0 0 0-1-1h-1.4'),
    'i-cloud': L('M4.6 12.6a3 3 0 0 1-.5-5.95 4 4 0 0 1 7.75-.9 2.95 2.95 0 0 1 .35 5.88c-.15.02-.3.03-.45.03z'),
    'i-cloud-down': L('M4.4 11.8a2.8 2.8 0 0 1-.45-5.56 3.8 3.8 0 0 1 7.35-.84 2.8 2.8 0 0 1 .8 5.4M8 7.4v6.4M5.9 11.8 8 13.9l2.1-2.1'),
    'i-server': L('M4.6 6h.01M4.6 11h.01M7 6h5M7 11h5', '<rect x="1.8" y="3.4" width="12.4" height="5" rx="1.2"/><rect x="1.8" y="8.4" width="12.4" height="5" rx="1.2"/>'),
    'i-apps': L('M2.4 2.4h4.4v4.4H2.4zM9.2 2.4h4.4v4.4H9.2zM2.4 9.2h4.4v4.4H2.4zM9.2 9.2h4.4v4.4H9.2z'),
    'i-history': L('M2.6 8a5.4 5.4 0 1 0 1.6-3.8M2.4 2.4v2.4h2.4M8 5.2V8l2 1.4'),
    'i-workspace': L('M1.8 6.2h12.4M4.6 4.2V2.6h4.4v1.6', '<rect x="1.8" y="4.2" width="12.4" height="9.4" rx="1.4"/>'),
    'i-smart': L('M1.8 4.2c0-.66.54-1.2 1.2-1.2h3l1.4 1.4H13c.66 0 1.2.54 1.2 1.2v6.2c0 .66-.54 1.2-1.2 1.2H3c-.66 0-1.2-.54-1.2-1.2zM8.9 10.1l1.5 1.5', '<circle cx="7.6" cy="8.8" r="1.8"/>'),
    'i-sync': L('M13 6.2A5.2 5.2 0 0 0 3.6 4.4M3 9.8a5.2 5.2 0 0 0 9.4 1.8M3.4 1.8v2.8h2.8M12.6 14.2v-2.8H9.8'),
    'i-usage': L('M8.6 2.2v11.6M8.6 7.4h5.6M1.8 9.6h6.8M11.4 7.4v6.4', '<rect x="1.8" y="2.2" width="12.4" height="11.6" rx="1.2"/>'),
    // v1.0 Strom Mind (§19)
    'i-mind': L('M8 4.6V2.4M8 13.6v-2.2M4.9 6.2 3 5.1M13 10.9l-1.9-1.1M4.9 9.8 3 10.9M13 5.1l-1.9 1.1', '<circle cx="8" cy="8" r="2.4"/><circle cx="8" cy="1.9" r=".5"/><circle cx="8" cy="14.1" r=".5"/><circle cx="2.6" cy="4.9" r=".5"/><circle cx="13.4" cy="11.1" r=".5"/><circle cx="2.6" cy="11.1" r=".5"/><circle cx="13.4" cy="4.9" r=".5"/>'),
    'i-inbox': L('M1.8 9.2h3.4l1 1.8h3.6l1-1.8h3.4M3.4 3.2h9.2l1.6 6v3.4c0 .66-.54 1.2-1.2 1.2H3c-.66 0-1.2-.54-1.2-1.2V9.2z'),
    'i-sparkle': L('M7.2 1.8 8.4 5.6l3.8 1.2-3.8 1.2-1.2 3.8L6 8 2.2 6.8 6 5.6zM12.4 10.2l.6 1.6 1.6.6-1.6.6-.6 1.6-.6-1.6-1.6-.6 1.6-.6z'),
    'i-pack': L('M8 1.8 14 4.6v6.8L8 14.2 2 11.4V4.6zM2 4.6l6 2.8 6-2.8M8 7.4v6.8M5 3.2l6 2.8'),
    'i-entity': L('M2 2h5.6l6.6 6.6-5.6 5.6L2 7.6z', '<circle cx="5" cy="5" r="1.1"/>'),
    'i-cluster': L('M6.2 6.6 9.8 5.2M6.4 9.8l3.4 1.2', '<circle cx="4.6" cy="8" r="2"/><circle cx="11.4" cy="4.4" r="1.8"/><circle cx="11.4" cy="11.6" r="1.8"/>'),
    'i-chat': L('M2.5 3.6c0-.9.7-1.6 1.6-1.6h7.8c.9 0 1.6.7 1.6 1.6v5.2c0 .9-.7 1.6-1.6 1.6H7.2L4.4 12.8v-2.4h-.3c-.9 0-1.6-.7-1.6-1.6zM5.3 5.4h5.4M5.3 7.4h3.6'),
    'i-stop': L('', '<rect x="4.5" y="4.5" width="7" height="7" rx="1.2" fill="currentColor"/>'),
    'i-send': L('M8 13V3.4M4 7.2 8 3.2l4 4'),
    'i-history': L('M2.6 8a5.4 5.4 0 1 0 1.6-3.8M2.4 2.6v2.6H5M8 5.2V8l2 1.4'),
    'i-clip': L('M12.6 7.6 8 12.2a3 3 0 0 1-4.2-4.2l5-5a2 2 0 0 1 2.8 2.8l-5 5a1 1 0 0 1-1.4-1.4l4.6-4.6'),
    'i-why': L('M6.1 6.1a2 2 0 1 1 2.6 1.9c-.4.15-.7.5-.7.95v.65M8 11.3v.1', '<circle cx="8" cy="8" r="6.2"/>')
  };

  const defs =
    '<linearGradient id="g-folder-back" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#E9A920"/><stop offset="1" stop-color="#D99512"/></linearGradient>' +
    '<linearGradient id="g-folder-front" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#FFD465"/><stop offset="1" stop-color="#FDBA2C"/></linearGradient>' +
    '<linearGradient id="g-img-sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#9C6BE0"/><stop offset="1" stop-color="#7B5BD6"/></linearGradient>' +
    '<linearGradient id="g-app" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#5BB1FF"/><stop offset="1" stop-color="#1767E0"/></linearGradient>' +
    '<linearGradient id="g-screen" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#7CC3FF"/><stop offset="1" stop-color="#3D8BF0"/></linearGradient>' +
    '<linearGradient id="g-pic" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#5AB8F5"/><stop offset="1" stop-color="#2E8FE0"/></linearGradient>' +
    '<linearGradient id="g-home" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#5C9DF5"/><stop offset="1" stop-color="#2E6FD8"/></linearGradient>' +
    '<linearGradient id="g-disk" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#F3F5F8"/><stop offset="1" stop-color="#C9CFD7"/></linearGradient>' +
    '<linearGradient id="g-vol" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#EAF2FC"/><stop offset="1" stop-color="#B8CCE6"/></linearGradient>';

  let sprite = `<svg xmlns="http://www.w3.org/2000/svg" aria-hidden="true" style="position:absolute;width:0;height:0;overflow:hidden"><defs>${defs}</defs>`;
  for (const [id, body] of Object.entries(Object.assign({}, ft, ui))) {
    sprite += `<symbol id="${id}" viewBox="0 0 16 16">${body}</symbol>`;
  }
  sprite += '</svg>';
  const holder = document.createElement('div');
  holder.innerHTML = sprite;
  document.body.prepend(holder.firstChild);

  // Extension -> icon id
  const groups = {
    'ft-pdf': 'pdf',
    'ft-image': 'png jpg jpeg gif heic heif webp tif tiff bmp svg ico icns raw cr2 nef arw dng psd ai sketch avif',
    'ft-audio': 'mp3 wav m4a aac flac ogg oga opus aif aiff alac wma mid midi caf',
    'ft-video': 'mp4 mov m4v avi mkv webm wmv flv mpg mpeg 3gp mts',
    'ft-archive': 'zip rar 7z tar gz tgz bz2 tbz xz txz zst lz lzma cab sit sitx jar war',
    'ft-disk-image': 'dmg iso img sparseimage sparsebundle vmdk vdi',
    'ft-code': 'js mjs cjs ts tsx jsx go py rb java kt kts c h cc cpp hpp m mm swift rs php cs scala lua pl r dart vue svelte html htm css scss sass less json jsonc yaml yml toml xml ini cfg conf sql graphql proto gradle make cmake mk lock env plist abap',
    'ft-exec': 'sh bash zsh fish command bat cmd ps1 exe bin run',
    'ft-text': 'txt md markdown rst log csv tsv rtf tex nfo text srt vtt',
    'ft-doc': 'doc docx pages odt dot dotx wpd',
    'ft-sheet': 'xls xlsx xlsm numbers ods xlsb',
    'ft-slides': 'ppt pptx key odp pps ppsx',
    'ft-font': 'ttf otf woff woff2 ttc'
  };
  const extMap = Object.create(null);
  for (const [id, list] of Object.entries(groups)) for (const e of list.split(' ')) extMap[e] = id;

  window.StromIcons = {
    forEntry(e) {
      if (e.isDir) return 'ft-folder';
      if (e.isPackage) return (e.ext === 'app' || /\.app$/i.test(e.name)) ? 'ft-app' : 'ft-package';
      return extMap[(e.ext || '').toLowerCase()] || 'ft-file';
    },
    place(icon) {
      const m = { desktop: 'ft-desktop', documents: 'ft-documents', downloads: 'ft-downloads', pictures: 'ft-pictures',
        music: 'ft-music', movies: 'ft-movies', videos: 'ft-movies', home: 'ft-home', disk: 'ft-disk', volume: 'ft-volume',
        applications: 'ft-app', apps: 'ft-app', folder: 'ft-folder', file: 'ft-file', icloud: 'ft-icloud', cloud: 'ft-cloud', airdrop: 'ft-airdrop', recents: 'ft-recents', network: 'ft-network', computer: 'ft-disk', tag: 'ft-tag', smart: 'ft-smart', workspace: 'ft-workspace' };
      return m[icon] || 'ft-folder';
    },
    svg(id, cls = 'fi') { return `<svg class="${cls}" aria-hidden="true"><use href="#${id}"/></svg>`; }
  };
})();

/* Names that contain bidirectional control characters (U+202A–U+202E, U+2066–U+2069, U+200E, U+200F) could
 * disguise a file's real extension (a name that reads "atxt.dcb" but is "a<RLO>bcd.txt"). Wherever a name is
 * drawn these characters are replaced by a visible ⟨U+XXXX⟩ marker, and nameHtml() puts the real extension in its
 * own isolated, left-to-right span at the end. */
(function () {
  'use strict';
  const TEST = /[‪-‮⁦-⁩‎‏]/;
  const ALL = /[‪-‮⁦-⁩‎‏]/g;
  const hex = (c) => c.charCodeAt(0).toString(16).toUpperCase().padStart(4, '0');
  const ESC = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
  const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ESC[c]);
  const has = (s) => TEST.test(String(s == null ? '' : s));
  // plain text (textContent, title, aria-label)
  const safe = (s) => { s = String(s == null ? '' : s); return TEST.test(s) ? s.replace(ALL, (c) => '⟨U+' + hex(c) + '⟩') : s; };
  // HTML for a name: markers are styled spans, the real extension is isolated at the end
  const mark = (s) => esc(s).replace(ALL, (c) => `<span class="bidi-mark" title="Hidden text-direction character U+${hex(c)}">⟨U+${hex(c)}⟩</span>`);
  function html(name, isDir) {
    name = String(name == null ? '' : name);
    if (!TEST.test(name)) return esc(name);
    const dot = isDir ? -1 : name.lastIndexOf('.');
    if (dot <= 0 || dot === name.length - 1) return `<bdi>${mark(name)}</bdi>`;
    return `<bdi>${mark(name.slice(0, dot + 1))}</bdi><span class="name-ext" dir="ltr">${mark(name.slice(dot + 1))}</span>`;
  }
  window.StromText = { safe, html, has };
})();
