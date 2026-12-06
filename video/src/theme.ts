// Colours are chosen here and nowhere else. Scenes ask for a role
// (what the colour means), never for a hex value, so a second theme
// changes every scene at once.

export type Role =
  | 'bg' | 'bgGrid' | 'panel' | 'panelEdge' | 'ink' | 'inkSoft' | 'inkFaint'
  | 'focus' | 'ok' | 'fail'
  | 'sip' | 'diameter' | 'media'
  | 'secret' | 'challenge' | 'key' | 'answer' | 'expected'
  | 'captionBg' | 'captionInk' | 'lockedLink';

export type Theme = { name: string; dark: boolean; roles: Record<Role, string> };

const paper: Theme = {
  name: 'paper',
  dark: false,
  roles: {
    bg: '#F4F1EA', bgGrid: '#E7E2D6', panel: '#FFFFFF', panelEdge: '#C9C2B3',
    ink: '#1C2230', inkSoft: '#4D5566', inkFaint: '#9AA0AB',
    focus: '#E2711D', ok: '#2E7D4F', fail: '#B8342F',
    sip: '#1F5FA8', diameter: '#7B4DB3', media: '#8A8F98',
    secret: '#B23A48', challenge: '#0F7F78', key: '#A86A12', answer: '#3F4FC8', expected: '#3F4FC8',
    captionBg: 'rgba(28,34,48,0.90)', captionInk: '#FFFFFF', lockedLink: '#2E7D4F',
  },
};

const night: Theme = {
  name: 'night',
  dark: true,
  roles: {
    bg: '#12161D', bgGrid: '#1B212B', panel: '#1D2430', panelEdge: '#3A4556', ink: '#EEF1F6',
    inkSoft: '#B5BDCA', inkFaint: '#6B7586',
    focus: '#FFB454', ok: '#5CCB8A', fail: '#FF7A70',
    sip: '#6FB2FF', diameter: '#C59BFF', media: '#8D96A5',
    secret: '#FF7D8C', challenge: '#4FD1C5', key: '#F2C14E', answer: '#9AA8FF', expected: '#9AA8FF',
    captionBg: 'rgba(240,243,248,0.94)', captionInk: '#12161D', lockedLink: '#5CCB8A',
  },
};

export const themes: Record<string, Theme> = { paper, night };

export const fonts = {
  ui: '"IMS UDP"',
  mono: '"IMS UD"',
};
