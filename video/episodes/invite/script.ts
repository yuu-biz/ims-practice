// The invite episode: an outgoing call from UE A, up to the moment
// the INVITE reaches UE B. Every length is in seconds and relative: a
// cue's beats and sound cues count from the start of that cue.
import type { Episode } from '../../src/timeline.ts';
import { topology } from './topology.ts';
import { s01 } from './scenes/send.ts';
import { s02 } from './scenes/resolve.ts';
import { s03 } from './scenes/deliver.ts';

export const episode: Episode = {
  title: '発信の INVITE が相手に届くまで',
  chapters: ['発信', '宛先を決める', '着信側へ'],
  topology,
  pace: { speakCps: 6, pause: 0.5, gap: 0.4, lead: 0.8, voiceLead: 0.15, maxCps: 7 },
  readings: {
    'INVITE': 'インバイト',
    'P-CSCF': 'ピー シーエスシーエフ',
    'S-CSCF': 'エス シーエスシーエフ',
    'I-CSCF': 'アイ シーエスシーエフ',
    'P-Asserted-Identity': 'ピー アサーテッド アイデンティティ',
    'Service-Route': 'サービス ルート',
    'Server-Name': 'サーバー ネーム',
    'Contact': 'コンタクト',
    'Route': 'ルート',
    'Path': 'パス',
    'HSS': 'エイチ エス エス',
    'DNS': 'ディー エヌ エス',
    'ENUM': 'イーナム',
    'LIR': 'エル アイ アール',
    'LIA': 'エル アイ エー',
    'URI': 'ユーアールアイ',
    'SIP': 'シップ',
    'Diameter': 'ダイアメーター',
  },
  scenes: [
    {
      id: 'S01', chapter: 0, title: 'A が INVITE を送る', draw: s01,
      cues: [
        { text: '同じ網に登録済みの A が B に電話をかける。\nINVITE は、どんな道で届くのか。', min: 4.0, beats: { q: 0 } },
        { text: '宛先は電話番号だけ。\nB の居場所を、A は知らない。', min: 6.0, beats: { card: -0.2 } },
        { text: 'まず P-CSCF へ。\n登録で決まった経路で送る。', min: 3.4, beats: { toP: 0 }, sfx: [['arrive', 1.9]] },
        { text: 'この実装では、Route に「term」が無ければ\nA から出ていく側と判断する。', min: 4.6, beats: { orig: 0 } },
        { text: 'A の名前を P-Asserted-Identity に入れる。\n網の中では、これを送り主として信用する。', min: 4.6, beats: { pai: 0 }, sfx: [['lift', 0.3]] },
        { text: 'そして、S-CSCF へ送る。', min: 3.0, beats: { toS: 0 }, sfx: [['arrive', 1.9]] },
      ],
    },
    {
      id: 'S02', chapter: 1, title: '番号を宛先に変える', draw: s02,
      cues: [
        { text: 'S-CSCF は、Route の「orig」で A 側の担当と分かる。\nA が登録済みかも確かめる。', min: 3.6, beats: { arrived: 0, reg: 3.0 }, sfx: [['match', 3.6]] },
        { text: '宛先はまだ電話番号。\nこれを SIP の宛先に変える。', min: 3.2, beats: { tel: 0 } },
        { text: 'DNS の ENUM へ。番号を逆順に並べた\nドメイン名で問い合わせる。', min: 4.2, beats: { enumQ: 0 }, sfx: [['arrive', 1.5]] },
        { text: 'DNS が返した URI が、\nINVITE の新しい宛先になる。', min: 4.4, beats: { enumA: 0, newUri: 2.4 }, sfx: [['arrive', 1.5], ['lift', 2.7]] },
        { text: 'B の網の入口の I-CSCF へ送る。', min: 3.2, beats: { toI: 0 }, sfx: [['arrive', 1.9]] },
      ],
    },
    {
      id: 'S03', chapter: 2, title: 'B に届く', draw: s03,
      cues: [
        { text: 'I-CSCF は、B の居場所を HSS に\nLIR（Diameter）で尋ねる。', min: 4.2, beats: { lir: 0 }, sfx: [['arrive', 1.7]] },
        { text: 'HSS は、B を担当する S-CSCF の名前を返す。', min: 4.2, beats: { lia: 0 }, sfx: [['arrive', 1.7]] },
        { text: 'INVITE をその S-CSCF へ転送する。\nこのラボでは担当が同じなので、同じノードに戻る。', min: 5.2, beats: { toS2: 0, back: 2.2 }, sfx: [['arrive', 1.9]] },
        { text: 'Route に「orig」が無いので、\nS-CSCF は B を担当する側として動く。', min: 4.0, beats: { term: 0 }, sfx: [['swell', 0]] },
        { text: 'B の登録を見つけ、宛先を Contact に、\n登録で決まった Path を Route に入れる。', min: 5.0, beats: { contact: 0, path: 2.8 }, sfx: [['lift', 0.3], ['lift', 3.1]] },
        { text: 'INVITE は P-CSCF へ戻る。\n今度は「term」があり、B へ向かう側と分かる。', min: 5.0, beats: { toP2: 0, pTerm: 2.2 }, sfx: [['arrive', 1.9]] },
        { text: 'B の登録が来たアドレスへ送る。\nこれで INVITE が B に着いた。', min: 4.4, beats: { toB: 0, done: 2.6 }, sfx: [['arrive', 1.9], ['done', 2.8]] },
        { text: 'この動画は、付加サービスの AS と\n音声の中継の制御を省いた。', min: 4.0, beats: { omit: 0 } },
      ],
    },
  ],
};
