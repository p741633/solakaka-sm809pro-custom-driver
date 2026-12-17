'use strict';
// Static presentation data shared by the UI. Protocol catalogues and sensor
// limits come from the local API, not from this file.

// The requested SOLAKAKA SM809 Pro photograph, bundled locally. The original
// 1024x1024 JPEG is retained as assets/sm809pro.jpg; the UI uses a transparent
// derivative so it works on both the dark and light backgrounds.
const SM809PRO_PHOTO = 'assets/sm809pro.png';

// Physical button number -> centre in percent of the 1024x1024 photograph.
// Marker positions describe the mouse photograph only; the protocol button
// numbering itself comes from the server and is never inferred from position.
const SM809PRO_BUTTONS = {
  1: { x: 35.84, y: 36.33 },
  2: { x: 33.69, y: 47.85 },
  3: { x: 36.82, y: 45.21 },
  4: { x: 40.82, y: 43.95 },
  5: { x: 34.67, y: 57.32 },
  6: { x: 38.38, y: 50.10 },
  7: { x: 38.38, y: 65.72 },
  8: { x: 41.02, y: 59.28 },
  9: { x: 41.31, y: 53.03 },
  10: { x: 41.99, y: 15.92 },
  11: { x: 41.99, y: 24.22 },
  12: { x: 50.78, y: 17.58 },
  13: { x: 69.53, y: 25.39 },
  14: { x: 61.04, y: 22.95 },
  15: { x: 63.18, y: 41.50 },
  16: { x: 63.18, y: 47.85 },
  17: { x: 61.04, y: 18.60 },
  18: { x: 61.04, y: 27.40 },
};

const MOUSE_BUTTON_NAMES = {
  240: 'Left click', 241: 'Right click', 242: 'Middle click',
  243: 'Back', 244: 'Forward',
};

const EXTRA_KEY_NAMES = {
  224: 'Ctrl (left)', 225: 'Shift (left)', 226: 'Alt (left)', 227: 'Win (left)',
  228: 'Ctrl (right)', 229: 'Shift (right)', 230: 'Alt (right)', 231: 'Win (right)',
};

// HID consumer-page usages used by the known media and browser actions.
const CONSUMER_NAMES = {
  0x00b5: 'Next track', 0x00b6: 'Previous track', 0x00b7: 'Stop',
  0x00cd: 'Play / pause', 0x00e2: 'Mute', 0x00e9: 'Volume +', 0x00ea: 'Volume -',
  0x0183: 'Media player', 0x018a: 'Mail', 0x0192: 'Calculator', 0x0194: 'This PC',
  0x0221: 'Browser: search', 0x0223: 'Browser: home', 0x0224: 'Browser: back',
  0x0225: 'Browser: forward', 0x0226: 'Browser: stop', 0x0227: 'Browser: refresh',
  0x022a: 'Browser: favorites',
};

const CHARGE_LABELS = { 0: 'On battery', 1: 'Charging', 2: 'Fully charged' };

// Visual swatches for the lighting modes (mode names are supplied by the
// server). Mode 15 is Always on; its swatch follows the selected colour.
const LIGHT_SWATCH = {
  0: '#3a3f46',
  1: 'radial-gradient(circle,#fff 0 2px,#233 3px) 0 0/12px 10px',
  2: 'linear-gradient(90deg,#f00,#ff0,#0f0,#0ff,#00f,#f0f)',
  3: 'linear-gradient(90deg,#f00,#f80,#ff0,#0f0,#0ff,#00f,#90f)',
  4: 'repeating-linear-gradient(90deg,#f00 0 14px,#0f0 14px 28px,#00f 28px 42px)',
  5: 'linear-gradient(90deg,#300,#f0f,#003)',
  6: 'radial-gradient(circle,#fff,#f80,#f00)',
  7: 'linear-gradient(90deg,#0ff,#f0f,#ff0)',
  15: '#00ffff',
};
