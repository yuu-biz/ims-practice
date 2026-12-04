// The registration video: what is on screen when, and what is said.
// Every length here is in seconds and relative: a cue's beats and sound
// cues count from the start of that cue, and each cue starts where the
// one before it ends (src/timeline.ts adds them up). The drawing code
// keys on the beat names.
import type { Episode } from '../../src/timeline.ts';
import { topology } from './topology.ts';
import { s01, s02, s03, s04 } from './scenes/intro.ts';
import { s05, s06 } from './scenes/cast.ts';
import { s07, s08 } from './scenes/first.ts';
import { s09, s10 } from './scenes/challenge.ts';
import { s11, s12, s13 } from './scenes/answer.ts';
import { s14, s15, s16, s17 } from './scenes/after.ts';
import { refresh } from './scenes/refresh.ts';

export const episode: Episode = {
  title: 'IMS に登録するとは何か',
  chapters: ['前提', '登録とは', '1回目の要求', '問い', '答え', '成立', 'そのあと'],
  topology,
  pace: { speakCps: 6, pause: 0.8, gap: 0.4, lead: 0.8, voiceLead: 0.15, maxCps: 7 },
  // Applied in this order, so a term comes before any shorter term inside
  // it (XRES before RES, SIP and IPsec before IP, CK, IK and OK before K).
  readings: {
    'S-CSCF': 'エス シーエスシーエフ',
    'P-CSCF': 'ピー シーエスシーエフ',
    'I-CSCF': 'アイ シーエスシーエフ',
    'Service-Route': 'サービス ルート',
    'Contact': 'コンタクト',
    'Path': 'パス',
    'REGISTER': 'レジスター',
    'INVITE': 'インバイト',
    'rspauth': 'アール エス ピー オース',
    'response': 'レスポンス',
    'HSS': 'エイチ エス エス',
    'IMS': 'アイ エム エス',
    'IMPU': 'アイ エム ピー ユー',
    'IMPI': 'アイ エム ピー アイ',
    'SIM': 'シム',
    'SIP': 'シップ',
    'IPsec': 'アイピーセック',
    'IP': 'アイピー',
    'URI': 'ユーアールアイ',
    'RTP': 'アール ティー ピー',
    'UE': 'ユー イー',
    'RAND': 'ランド',
    'AUTN': 'エー ユー ティー エヌ',
    'XRES': 'エックス レス',
    'RES': 'レス',
    'SQN': 'エス キュー エヌ',
    'MAC': 'マック',
    'CK': 'シー ケー',
    'IK': 'アイ ケー',
    '200 OK': 'にひゃく オーケー',
    'OK': 'オーケー',
    '401': 'ヨンマルイチ',
    'K': 'ケー',
    '網': 'もう',
  },
  scenes: [
    {
      id: 'S01', chapter: 0, title: '', header: false, draw: s01,
      cues: [
        { text: '電波がつながった。', min: 3.4, sfx: [['arrive', 1.8]] },
        { text: 'インターネットも使える。', min: 3.6, beats: { net: 0 }, sfx: [['arrive', 2]] },
        { text: 'でも、電話を受ける準備は\nまだ終わっていない。', min: 2.3, beats: { call: 0 } },
        { hold: 10, beats: { title: 0.5 }, sfx: [['swell', 1]] },
      ],
    },
    {
      id: 'S02', chapter: 0, title: '携帯の網の三つの層', draw: s02,
      cues: [
        { text: '携帯の網は、三つの層に分けると\n見通しがよくなる。', min: 3.1 },
        { text: 'アクセス網は、電波で端末を網につなぐ。', min: 1.7, beats: { access: 0 } },
        { text: 'パケットコアは、IP の通り道を用意する。\nインターネットへの道も、ここを通る。', min: 9.6, beats: { core: 0 } },
        { text: 'IMS は、電話などのサービスを受け持つ。\n登録の相手は IMS。', min: 1.8, beats: { ims: 0 } },
        { text: 'この動画は、IMS 用の IP 接続が\nできたところから始める。', min: 4.3, beats: { start: 0 }, sfx: [['match', 0]] },
        { text: 'IMS の窓口（P-CSCF）の場所も\n端末はもう知っている。', say: 'IMS の窓口、P-CSCF の場所も、端末はもう知っている。' },
      ],
    },
    {
      id: 'S03', chapter: 0, title: '電話の二つの仕事', draw: s03,
      cues: [
        { text: '電話には、二つの仕事がある。', min: 1.6 },
        { text: '一つは合図。誰を、どこで呼び出すかを伝える。\nこの合図に SIP を使う。', min: 10.3, beats: { sig: 0 } },
        { text: 'もう一つは、話した声を運ぶこと（RTP）。', say: 'もう一つは、話した声を運ぶこと。これには RTP を使う。', min: 9.3, beats: { voice: 0 } },
        { text: '登録は、合図の側の準備。', min: 4.8, beats: { focus: 0 } },
        { text: '登録が済んでも、声はまだ流れない。' },
      ],
    },
    {
      id: 'S04', chapter: 0, title: 'この動画の例', music: 0, draw: s04,
      cues: [
        { text: 'この動画で追うのは、この場合。', min: 6.0 },
        { text: '条件が変わると、やり取りの数も変わる。\nここでは、いちばん基本の成功例を追う。' },
      ],
    },
    {
      id: 'S05', chapter: 1, title: '登録に関わる五つの役割', lead: 0.5, draw: s05,
      cues: [
        { text: '登録に関わる役割は五つ。' },
        { text: '端末（UE）。登録を申し込む側。', say: '端末は UE。登録を申し込む側。', min: 1.9, beats: { ue: 0 } },
        { text: '網の窓口（P-CSCF）。\n端末からの SIP を最初に受け取る。', say: '網の窓口は P-CSCF。端末からの SIP を、最初に受け取る。', min: 9.3, beats: { pcscf: 0 } },
        { text: '担当への案内（I-CSCF）。\nこの利用者を受け持つ S-CSCF へ要求を回す。', say: '担当への案内は I-CSCF。この利用者を受け持つ S-CSCF へ、要求を回す。', min: 9.3, beats: { icscf: 0 } },
        { text: '登録の担当（S-CSCF）。\n本人を確かめ、登録を受け付けて覚えておく。', say: '登録の担当は S-CSCF。本人を確かめ、登録を受け付けて覚えておく。', min: 9.3, beats: { scscf: 0 } },
        { text: '加入者情報（HSS）。\n契約の情報と、認証の材料を持つ。', say: '加入者情報は HSS。契約の情報と、認証の材料を持つ。', min: 9.3, beats: { hss: 0 } },
        { text: 'どれも役割の名前。\n1 台ずつの機械とは限らない。', min: 1.9, beats: { note: 0 } },
      ],
    },
    {
      id: 'S06', chapter: 1, title: '登録で作るもの', draw: s06,
      cues: [
        { text: '登録で作るのは、この利用者あての\n「届け先の記録」。', min: 2.2 },
        { text: '誰として。公開の名前（IMPU）。\n電話番号や SIP の URI。', say: '誰として。公開の名前で、IMPU と呼ぶ。電話番号や SIP の URI。', min: 1.7, beats: { who: 0 } },
        { text: 'どの端末へ。連絡先（Contact）。\n今この端末に届くアドレス。', say: 'どの端末へ。連絡先で、Contact と呼ぶ。今この端末に届くアドレス。', min: 1.8, beats: { where: 0 } },
        { text: 'どの経路で。窓口を通って届ける道（Path）。', say: 'どの経路で。窓口を通って届ける道で、Path と呼ぶ。', min: 1.8, beats: { path: 0 } },
        { text: 'いつまで。期限が来て更新が無ければ、記録は消える。', min: 1.8, beats: { until: 0 } },
        { text: '本人を確かめるときは、\n別の名前（IMPI）を使う。', say: '本人を確かめるときは、別の名前、IMPI を使う。', min: 1.9, beats: { impi: 0 } },
        { text: '契約の情報は、前から HSS にある。\n登録は、加入者を新しく作ることではない。', min: 1.8, beats: { hss: 0 } },
      ],
    },
    {
      id: 'S07', chapter: 2, title: '最初の REGISTER', draw: s07,
      cues: [
        { text: '端末が最初の REGISTER を送る。\n名前と連絡先は入っているが、答えはまだ無い。', min: 7.9, beats: { card: -0.3 } },
        { text: 'まず、IMS の窓口の P-CSCF へ。', min: 3.1, beats: { toP: 0 }, sfx: [['arrive', 2]] },
        { text: '窓口は、自分を通る道（Path）を書き足し、\nホーム網の入口の I-CSCF へ回す。', say: '窓口は、自分を通る道、Path を書き足し、ホーム網の入口の I-CSCF へ回す。', min: 3.0, beats: { toI: 0 } },
        { text: 'I-CSCF は HSS に、\nこの利用者の担当を問い合わせる。', min: 6.8, beats: { uar: 0, uaa: 4 } },
        { text: '初めての登録なので、担当はまだ無い。\nI-CSCF が、条件に合う S-CSCF を選ぶ。', min: 1.5, beats: { choose: 0 } },
        { text: '選んだ S-CSCF へ REGISTER を届ける。', min: 3.0, beats: { toS: 0 }, sfx: [['arrive', 2]] },
        { text: 'S-CSCF は、答えの無い REGISTER を受け取った。\nまず、本人かどうかを確かめる。', min: 3.1, beats: { arrived: 0 } },
      ],
    },
    {
      id: 'S08', chapter: 2, title: '問いの材料を用意する', draw: s08,
      cues: [
        { text: 'S-CSCF は HSS に、認証の材料を求める。', min: 6.6, beats: { mar: -0.2, zoom: 3.7 } },
        { text: 'HSS は、この利用者の鍵 K と\n新しく作った乱数 RAND から計算する。', min: 7.0, beats: { calc: 4.3 } },
        { text: '出てくるのは五つの値。', min: 3.3, beats: { vector: 0 }, sfx: [['swell', 0]] },
        { text: 'RAND、AUTN、XRES、CK、IK。\nこの一式を認証ベクトルと呼ぶ。', min: 2.5, beats: { vectorName: 0 } },
        { text: 'HSS が送るのは、この一式だけ。\nK は HSS の外へ出ない。', min: 6.4, beats: { leave: 0, maa: 3.5 }, sfx: [['arrive', 5.5]] },
        { text: 'S-CSCF は、正しい答えを確かめるための XRES と、\n鍵 CK・IK を手元に置いて待つ。', min: 2.5, beats: { keep: 0 } },
        { text: 'HSS は担当の S-CSCF を書き留める。\nただし、まだ登録済みではない。', min: 1.3, beats: { hssNote: 0 } },
      ],
    },
    {
      id: 'S09', chapter: 3, title: '401 は失敗ではない', lead: 0.5, draw: s09,
      cues: [
        { text: 'S-CSCF は、受け取った値で\n端末への「問い」を作って返す。', min: 2.6, beats: { card: 0.5 }, sfx: [['swell', 0.5]] },
        { text: 'これが 401。失敗ではなく\n「答えてください」という応答。', min: 1.6, beats: { meaning: 0 } },
        { text: '401 は、来た道を戻っていく。', min: 4.4, beats: { send: 0 } },
        { text: '窓口の P-CSCF は、CK と IK を取り出して\n手元に残す。', min: 2.7, beats: { strip: 0 }, sfx: [['lift', 0]] },
        { text: '端末に届くのは、問いの材料の\nRAND と AUTN だけ。', min: 3.5, beats: { toUE: 0 }, sfx: [['arrive', 1.8]] },
        { hold: 2.8, beats: { zoomUE: 0.2 } },
      ],
    },
    {
      id: 'S10', chapter: 4, title: '端末の中で答えを作る', music: 0, lead: 0.5, draw: s10,
      cues: [
        { text: '端末の中では、SIM が問いを確かめる。\nSIM には、網と共有する鍵 K がある。', min: 7.1, beats: { split: 0.5, key: 2.5 } },
        { text: 'K は SIM の外へ出ない。\nどの信号にも載らない。', min: 1.6, beats: { keyStays: 0 } },
        { text: 'SIM は K、RAND、AUTN の中の番号から\nMAC を計算する。', min: 4.5, beats: { mac: 0 } },
        { text: 'AUTN の MAC と一致した。\nK を知るホーム網が作った問いだと分かる。', min: 2.0, beats: { match: 0 }, sfx: [['match', 0]] },
        { text: '番号 SQN も確かめる。\n前に使った問いの使い回しではない。', min: 2.0, beats: { sqn: 0 }, sfx: [['match', 0.3]] },
        { text: '確かめが通ると、SIM は\nRES と、鍵 CK・IK を作る。', min: 7.1, beats: { derive: 0 }, sfx: [['swell', 0]] },
        { text: 'CK と IK は、P-CSCF が受け取った鍵と同じ値。\n送らなくても、両端で同じ鍵がそろう。', min: 1.5, beats: { sameKeys: 0 } },
        { text: '端末は RES と鍵から、\nSIP で送る答え（response）を計算する。', say: '端末は RES と鍵から、SIP で送る答え、response を計算する。', min: 3.6, beats: { answer: 0 } },
        { text: '送るのは RES そのものではない。\nRES と鍵から計算した答えだけ。', min: 2.4, beats: { response: 0 }, sfx: [['swell', 0]] },
        { text: 'K、RES、CK、IK は端末に残る。', min: 1.5, beats: { stays: 0 } },
        { text: '答えを、2 回目の REGISTER に入れる。', min: 8.7, beats: { pack: 0, zoomOut: 7 } },
        { hold: 2.6 },
        { text: '同じ鍵を持つ端末と窓口のあいだは、\nこの鍵で保護できる（標準では IPsec）。', say: '同じ鍵を持つ端末と窓口のあいだは、この鍵で保護できる。標準では、IPsec。', min: 2.6, beats: { protect: 0 }, sfx: [['done', 0.2]] },
        { text: '保護するのは端末と窓口のあいだ。\n通話の声を暗号化する話とは別。', min: 8.5, beats: { protectEnd: 7.3 } },
      ],
    },
    {
      id: 'S11', chapter: 4, title: '答えを届ける', draw: s11,
      cues: [
        { text: '答えを入れた REGISTER が、\n保護された区間を通って窓口へ。', min: 3.7, beats: { toP: 0.7 }, sfx: [['arrive', 2.5]] },
        { text: '窓口は「保護された区間から届いた」と書き添えて、\nホーム網へ回す。', min: 3.1, beats: { toI: 0 } },
        { text: 'I-CSCF がもう一度 HSS に聞くと、\n今度は、書き留めてあった担当の名前が返る。', min: 6.8, beats: { uar: 0, uaa: 4 } },
        { text: '答えは、問いを出した同じ S-CSCF に届く。', min: 3.9, beats: { toS: 0 }, sfx: [['arrive', 1.8]] },
      ],
    },
    {
      id: 'S12', chapter: 5, title: '答えを確かめて登録する', music: 0, draw: s12,
      cues: [
        { text: 'S-CSCF は、届いた答えが正しいかを確かめる。', min: 4.0, beats: { zoom: 0.2 } },
        { text: '手元の XRES と鍵から、端末と同じ方法で\n期待する答えを計算する。', min: 4.0, beats: { calc: 0, expected: 2 } },
        { text: '二つが一致した。\n鍵 K を持つ SIM からの答えだと分かる。', min: 3.6, beats: { compare: 0 }, sfx: [['match', 1.4]] },
        { text: '答えのほかにも、同じ呼び出しか、\n出した問いへの答えかを確かめる。', min: 5.0, beats: { checks: 0 } },
        { text: 'S-CSCF は HSS に登録を伝え、\nこの利用者のサービスの情報を受け取る。', min: 9.9, beats: { leave: 0, sar: 3.5, saa: 7 } },
        { text: 'そして、届け先の記録を保存する。\n公開の名前、連絡先、経路、期限。', min: 3.5, beats: { store: 0 } },
        { text: 'S-CSCF の状態は「認証待ち」から\n「登録済み」に変わった。', min: 1.6, beats: { state: 0 }, sfx: [['done', 0]] },
      ],
    },
    {
      id: 'S13', chapter: 5, title: '200 OK で端末に伝わること', draw: s13,
      cues: [
        { text: 'S-CSCF は 200 OK を返す。\n中身は、端末がこれから使う情報。', min: 1.3, beats: { card: -0.3 } },
        { text: '200 OK も、来た道を戻る。', min: 7.7, beats: { send: 0 }, sfx: [['arrive', 5.4]] },
        { text: '端末は rspauth を確かめる。\n網も正しい答えを知っていた、という印。', min: 2.0, beats: { rsp: 0 }, sfx: [['match', 0.7]] },
        { text: '端末は、期限と、発信に使う経路（Service-Route）、\n使える公開の名前を覚える。', say: '端末は、期限と、発信に使う経路の Service-Route、それに使える公開の名前を覚える。', min: 2.3, beats: { store: 0 } },
        { text: 'Path は、網からこの端末へ届けるときの道。\nS-CSCF が覚える。', min: 2.8, beats: { path: 0 } },
        { text: 'Service-Route は、端末からサービスへ向かう道。\n端末が覚える。向きと、覚える側が違う。', min: 2.8, beats: { sroute: 0 } },
      ],
    },
    {
      id: 'S14', chapter: 6, title: 'この例のやり取り全体', music: 2, draw: s14,
      cues: [
        { text: 'ここまでのやり取りを、時間の順に並べる。', min: 9.8, beats: { draw: 0.2 } },
        { text: 'この例では、端末が送る REGISTER は 2 回。', min: 1.6, beats: { registers: 0 } },
        { text: '認証の問い（401）は 1 回。', say: '認証の問い、401 は、1 回。', min: 1.5, beats: { challenge: 0 } },
        { text: '再同期が要る場合などは、やり取りが増える。\nいつも 2 回とは限らない。', min: 1.1, beats: { caveat: 0 } },
      ],
    },
    {
      id: 'S15', chapter: 6, title: '登録のあと', draw: s15,
      cues: [
        { text: '登録が済んでも、通話はまだ始まっていない。', min: 1.2 },
        { text: '電話をかけるときは、別の要求（INVITE）で\n相手を呼び出し、そのあと声が流れる。', say: '電話をかけるときは、INVITE という別の要求で相手を呼び出し、そのあと声が流れる。' },
        { text: '登録には期限がある。\nこの例では、網が 3600 秒と決めた。', min: 12.8, beats: { timer: 0 } },
        { text: '期限が来る前に、端末は\nもう一度 REGISTER を送って更新する。', min: 7.1, beats: { refresh: 0 }, sfx: [['arrive', 1.6]] },
        { text: '更新のたびに 401 が来るとは限らない。', min: 7.9 },
        { text: '更新しなければ、届け先の記録は消え、\nこの端末へ電話を届けられなくなる。', min: 6.4, beats: { expire: 0 }, sfx: [['lift', 4.2]] },
      ],
    },
    {
      id: 'S16', chapter: 6, title: '登録の前と後', music: 2, draw: s16,
      cues: [
        { text: '前と後で、変わったこと。', min: 2.6, beats: { after: 3.2 } },
        { text: '四つの役割に、それぞれ新しい状態ができた。', min: 9.4 },
        { text: '登録とは、この利用者に、この端末へ、\nこの経路で、この期限まで届けられる状態を作ること。', sfx: [['done', 0]] },
        { text: '電話をかける手順は、\nこの準備の上で動く。' },
      ],
    },
    {
      id: 'S17', chapter: 6, title: '', header: false, lead: 0, draw: s17,
      cues: [
        { hold: 12 },
      ],
    },
    {
      id: 'P3', chapter: 6, title: '期限の前の更新', probe: true, lead: 0.5, draw: refresh,
      cues: [
        { text: '期限が近づくと、端末は更新の REGISTER を送る。\n通るのは、保護された区間。', min: 6.3, beats: { send: 0.5 }, sfx: [['arrive', 2.1]] },
        { text: 'I-CSCF が HSS に聞くと、\n担当の S-CSCF の名前が返る。', min: 7.2, beats: { uar: 0, uaa: 2.2, toS: 5 } },
        { text: 'S-CSCF は、保護された区間から届いたことと、\n登録済みの連絡先かを確かめる。', min: 6.4, beats: { check: 0 } },
        { text: 'この実装は、ここで新しい問い（401）を出さない。\n網の判断で、改めて認証することもある。', say: 'この実装は、ここで新しい問い、401 を出さない。網の判断で、改めて認証することもある。', min: 8.8, beats: { noChallenge: 0 } },
        { text: 'HSS に更新を伝え、期限を延ばす。', min: 4.6, beats: { sar: 0, saa: 2.2, timer: 3 }, sfx: [['match', 3]] },
        { text: '200 OK が、新しい期限を端末に伝える。', min: 7.1, beats: { ok: 0 }, sfx: [['done', 5.4]] },
        { text: '更新は、期限が来る前に繰り返す。\n更新が止まれば、記録は期限で消える。' },
      ],
    },
  ],
};
