# 発信の INVITE が相手に届くまで（試作の回 invite）

## 中心の問い

端末 A が電話番号を宛先にして INVITE を送ると、網の中の誰が何をして、端末 B に届くのか。

## 想定する前提

スマートフォンで電話をかけたことがある。SIP、CSCF の名前は知らないが、登録（端末が IMS に自分の居場所を預けること）が先に済んでいるとは聞いている。

## 例の条件（画面にも出す）

端末 A と端末 B は同じ網に登録済み。呼び出しがそのまま成功する場合の、INVITE が B に着くところまで。183 以降の応答、PRACK、ACK、メディアは扱わない。付加サービスの AS（MMTel AS）と、音声の中継ノードの制御は、動画では省く（最後の字幕で言う）。

## 見終わって説明できること

1. A の INVITE の宛先は電話番号で、A は B の居場所を知らない。
2. 網は、INVITE の Route の印で、発信側か着信側かを見分ける。
3. 番号は DNS（ENUM）で SIP の宛先に変わり、I-CSCF が HSS に尋ねて、B の担当の S-CSCF が分かる。
4. B の担当の S-CSCF は、B が登録した Contact と Path を使って、INVITE を B の P-CSCF 経由で B に届ける。

## 場面（舞台は全場面で同じ）

| ID | 問い | 見せる変化 | 見たあとで一文で言える答え |
| --- | --- | --- | --- |
| S01 | A の INVITE は最初に何を持ち、P-CSCF は何をするか | INVITE の中身のカード。A から P-CSCF へ。P-CSCF が A の名前を足し、Record-Route を加えて S-CSCF へ | INVITE は番号だけを宛先にして出て、P-CSCF が「A から出ていく側」と判断して名前を足し、S-CSCF へ回す |
| S02 | 番号のままでは回せない宛先を、S-CSCF はどうするか | S-CSCF が発信側として動く。DNS（ENUM）に問い合わせて、番号が SIP の URI に変わる。I-CSCF へ | S-CSCF が DNS で番号を SIP の宛先に変え、B のホーム網の入口の I-CSCF へ送る |
| S03 | B はどこにいて、INVITE はどう届くか | I-CSCF が HSS に LIR で尋ねる。同じ S-CSCF に戻り、着信側として動く。P-CSCF を 2 回目に通って B へ | HSS が B の担当の S-CSCF を教え、その S-CSCF が登録の Contact と Path で、B の P-CSCF 経由で B に届ける |

## 演出

- 舞台は 1 つ。上の行に B（P-CSCF の真上）、DNS、HSS。下の行に A、P-CSCF、S-CSCF、I-CSCF。INVITE は往路を実線の上の線、戻りを下の線で描く。
- 同じ P-CSCF と S-CSCF を 2 回通ることを、2 回目に「着信側」の印を付けて見せる。
- 値の札は、P-CSCF が足したもの（P-Asserted-Identity、Record-Route）と、S-CSCF が書き換えたもの（宛先、Path）。
