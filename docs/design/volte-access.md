# VoLTE のアクセス網

この記録は VoLTE の手順を見せるためのアクセス網（EPC と PCRF のスタブ）と、IMS-AKA の扱いの設計です。調査の記録は [volte.md](../background/volte.md) にあります。

## 選んだこと

- 最初のアクセス網は EPC（4G）にしました。公開されている解説資料が多く、Diameter で一貫して見られるためです。
- EPC と PCRF はスタブにし、役割 `epc` に置きます。
- UE と EPC スタブのあいだは TS 24.301 の ESM のメッセージに合わせた HTTP の API にします。
- UE の IP アドレスは加入者ごとの静的なアドレスにします。
- IMS-AKA は既定では sec-agree と保護ポートの手順だけを行い、ESP をかけません。ESP（暗号化は null）はオーバーライド用の構成で有効にし、秘匿までかける構成はその上に重ねる別のオーバーライド用のファイルにします。
- AKA の版は AKAv2-SHA-256（RFC 4169）と AKAv1-MD5（RFC 3310）の両方にします。
- P-CSCF と PCRF のあいだは Diameter の Rx（TS 29.214）です。

| 主題 | 作り |
| --- | --- |
| UE と EPC スタブの境界 | UE の側に `AccessNetwork` のインタフェースを置き、EPC スタブへの HTTP のクライアントで実装します。メッセージの名前と項目は TS 24.301 の ESM のメッセージに合わせ、本文は JSON にします。bearer の活性化や解放のような網からの通知は、Server-Sent Events で送ります。NAS と S1 を省いたことを `SIMPLIFIED:` に書きます。SMS を NAS で届けるときは、同じインタフェースの後ろに NAS の実装を置きます。スタブを、インタフェースの境界で本格的な実装に差し替えられるようにするためです。 |
| UE の IP アドレス | 加入者ごとの静的なアドレス（TS 23.401 5.3.1.1）にし、今の 1 つのブリッジ（ims0）に置きます。TUN は使いません。TUN はコンテナに NET_ADMIN が要るので、Open5GS と UERANSIM の構成で扱います。1 つのブリッジのままなら、キャプチャ（[environment-capture.md](environment-capture.md)）を変えずに済み、ホスト固有のネットワーク設定にも依りません。GTP-U と SGi を省いたことを `SIMPLIFIED:` に書きます。 |
| IPsec | ESP はオーバーライド用の構成（`deploy/esp/`）で有効にし、既定は無効のままにします。暗号化は null にし、完全性の保護だけをかけます。TS 33.203 6.3 は完全性の保護をどの場合にも求め、秘匿は P-CSCF の方針が求めるときだけです（6.2）。`ealg=null` は sec-agree が運ぶ値の 1 つなので（Annex H）、実際の網にある組み合わせです。カーネルへの設定は `internal/ipsec` が `ip xfrm` のコマンドで行います。学習者が同じコマンドを手で打って `ip xfrm state` で結果を見られるようにするためで、netlink のライブラリを追加せずに済みます。P-CSCF と UE のコンテナには NET_ADMIN が要ります。既定にしない理由は下の「ESP を既定にしない理由」に、秘匿までかける構成は「秘匿までかける構成」にあります。 |
| 平文の AKA | 既定では sec-agree（Security-Client、Security-Server、Security-Verify）と保護ポートの手順はそのまま行い、ESP だけを省きます。学習者がキャプチャで sec-agree の手順を見られるようにするためです。sec-agree を行って ESP だけを省く形は標準に無いので、`SIMPLIFIED:` に理由を書きます。IPsec を使わない AKA は、標準では TLS の上の AKAv2-SHA-256 だけです（TS 24.229 4.2B.1）。ESP を有効にすると、暗号化が null なのでキャプチャの中身は読めたまま、組み合わせは標準どおりになります。 |
| AKA の版 | S-CSCF は AKAv2-SHA-256（RFC 4169）と AKAv1-MD5（RFC 3310）の両方を、AKAv2-SHA-256 を先にして示し、UE が選んだ版で response を確かめます。UE シミュレータは AKAv2-SHA-256 で答えます。TS 33.203 6.1.1 が求める形です。ただし TS 24.229 5.4.1.2.1A の項目 1 c は、401 の algorithm を「Authorization で受け取った値」にすると書いています。そこで、algorithm を指定してきた REGISTER にはその 1 つだけを返し、指定が無いとき（TS 24.229 5.1.1.2.2 の項目 a が UE に求める形）に両方を示します。独立した試験相手の SIPp（[ue-simulator.md](ue-simulator.md)）は AKAv2 に対応しないので、最初の REGISTER で AKAv1-MD5 を指定し、AKAv1-MD5 だけの challenge を受け取ります。2 つの条項が食い違っているので、どちらの条項にも従える形を選びました。 |
| PCRF スタブ | 役割 `epc` の中に置きます。PGW のスタブとのあいだの Gx はプロセスの中の関数の呼び出しにし、`SIMPLIFIED:` に書きます。P-CSCF とのあいだの Rx は Diameter（TS 29.214）です。 |
| EPC を通らない UE | ホストのソフトフォンのように EPC を通らない UE では、PCRF が IP-CAN_SESSION_NOT_AVAILABLE を返します。そのとき P-CSCF は、その UE の呼で Rx を使わずに進めます。 |
| P-CSCF のダイアログ | P-CSCF は、自分で BYE を作るのに要るダイアログの情報（相手の Contact、To と From、CSeq、Route）を `Store` の後ろに置きます。bearer を失ったときに、網の側から呼を切るためです（TS 24.229 5.2.8.1.2）。どの台でもこの情報を読めるように、`Store` の後ろに置きます（[state-redundancy.md](state-redundancy.md)）。 |

コーデック（AMR と AMR-WB、UE の offer の順）は [codecs.md](codecs.md) にあります。

## ESP の試作の結果

ESP（暗号化は null）をオーバーライド用の構成で有効にする形を試しました。

| 確かめたこと | 結果 |
| --- | --- |
| TS 33.203 が null の暗号化を認めるか | 認めます。Annex H の `ealg` の値に `null` があり、`ealg` が無いときの既定も null です。6.2 は秘匿を P-CSCF の方針が求めるときだけかけるものとし、7.2 は UE が秘匿のアルゴリズムを示さなかったときに P-CSCF が null を選ぶか手順を中断するかを方針で決めるとしています。完全性の保護は 6.3 がどの場合にも求めます。 |
| 鍵の導出 | Annex I が、HMAC-SHA2-256-128 のとき IK_ESP を TS 33.220 Annex B.2.0 の鍵導出関数で作ります。入力の鍵は CK \|\| IK、S は FC = 0x5A、P0 = "HMAC-SHA2-256-128"、L0 = 0x0011 で、出力は 256 ビットです。これは RFC 4868 の AUTH_HMAC_SHA2_256_128 の鍵長と一致します。 |
| カーネルへの入れ方 | `ip xfrm` のコマンドを 1 つずつ実行します。寿命はカーネルに渡さず、SIP のアプリケーションが持ちます（TS 33.203 7.1 NOTE 4、7.4）。1 回の認証で state が 4 つ、policy が 8 つ（4 つのアソシエーション × UDP と TCP）です。policy から state を指すのは reqid で、SPI と同じ値を入れます。同じ 2 つのアドレスの間に出ていく state が 2 つあり、ポートと SPI しか違わないためです。`ip xfrm` のセレクタはポートを `proto udp` か `proto tcp` の下でしか書けないので、policy をトランスポートごとに分けます。`-batch` でまとめて渡すのはやめました。理由は下の「カーネルで分かったこと」にあります。 |
| 保護クライアントポート | 取り決めるだけでなく開きます。アソシエーションの組は、片方の端のクライアントポートともう片方のサーバーポートの間にあるので（7.1）、ほかのポートから出たパケットはどのアソシエーションにも当たりません。`internal/sip` の transport に、要求を送るためのクライアントポートを追加しました。応答は、要求が届いたポートから返します。 |
| Go の試験（この環境） | 通ります。合意からカーネルのパラメータへの変換と IK_ESP の導出は純粋な関数で、`internal/ipsec` の試験で確かめます。P-CSCF と UE が、challenge のとき・登録を解除したとき・認証に失敗したときにカーネルを呼ぶことも試験で確かめます。 |
| カーネルでの動作（この環境） | 確かめられません。`ip xfrm state add` が「Requested type not found」で失敗します。ESP の xfrm がこのカーネルに無いためです。`ecb(cipher_null)` は `/proc/crypto` にあり、`ip` も ESP には `enc` か `aead` が要ると言うので、コマンドの形だけは確かめました。 |
| Wireshark での読み方 | ESP の設定で完全性のアルゴリズムを教えると、中の SIP を読めます。ESP SAs の表に `IPv4,*,*,*,NULL,,HMAC-SHA-256-128 [RFC4868],` の 1 行を追加し、`esp.enable_encryption_decode` を入れます。鍵はどちらも要りません。暗号化は null なので復号するものが無く、完全性の検査は別の設定です。設定が無ければ、キャプチャには `ESP (SPI=0x...)` しか出ません。 |
| 推定の設定だけで読めるか | 読めます。`esp.enable_null_encryption_decode_heuristic`（GUI では **Attempt to detect/decode NULL encrypted ESP payloads**）は、完全性チェック値の長さを 12、16、24、32 オクテットの順に試し、padding と次ヘッダが整う最初の長さを採ります。tshark 4.2.2 の設定の説明文にそう書いてあり、`libwireshark.so.17` の文字列でも確かめました。16 オクテットの HMAC-SHA2-256-128 の ESP パケットを 500 個組み立てて与えると、500 個とも中の SIP を読みました。パケットを組み立てたのは、この環境のカーネルに ESP の xfrm が無く（`state add` が `Requested type not found`）、カーネルに作らせられないためです。完全性チェック値を 0 で埋めたパケットでは読めません。12 オクテットと見た場合の padding と次ヘッダがどちらも 0 になり、推定がそこで止まるからです。本物の完全性チェック値は HMAC を切り詰めた値なので、この止まり方はしません。それでも長さを推定することに変わりはないので、確認の側（`scripts/e2e-esp.sh`）はアルゴリズムを明示する ESP SAs の行を使います。 |
| Compose と CI | `scripts/e2e-esp.sh` と CI の `e2e-esp` のジョブで確かめます。Docker の無い環境で作ったので、Compose での結果はありません。CI では、カーネルが 4 つのアソシエーションと 8 つの policy を持ち、REGISTER、INVITE、200 (OK)、BYE が ESP の中を通り、登録を解除したあとにアソシエーションが残らないことを確かめました。そこに至るまでに直したことは、下の「カーネルで分かったこと」にあります。 |
| Windows の Docker Desktop | 通ります。Windows 11 Pro 25H2、Docker Desktop 4.94.0（Engine 29.8.2、Compose v5.5.1）、バックエンドは WSL2 で、カーネルは 6.18.33.1-microsoft-standard-WSL2 です。`docker compose -f compose.yaml -f deploy/esp/esp.yaml up -d --build` のあとで `scripts/e2e-esp.sh` を実行すると、17 項目がすべて通りました。ESP のパケットの数、ESP の中の REGISTER、INVITE、200 (OK)、BYE の数、state と policy の形は、CI と同じでした。登録を解除したあとには、state も policy も残りませんでした。このカーネルでは `CONFIG_XFRM_USER` と `CONFIG_INET_ESP` がモジュールですが、`NET_ADMIN` を付けたコンテナで `ip xfrm` を使うと、手動で読み込まなくても読み込まれました。 |

## ESP を既定にしない理由

試作が通ったあとも、ESP はオーバーライド用の構成（`deploy/esp/`）で有効にする形のままにし、既定にはしません。理由は 3 つです。

- 要件では、既定で信号を暗号化しません。キャプチャをそのまま読めるようにするためです。ESP の暗号化は null で、かかるのは完全性の保護だけですが、それでも Wireshark に ESP の中を読ませる設定が要ります。設定が無ければ、見えるのは `ESP (SPI=0x...)` だけです。既定の構成は、設定なしで読める状態に保ちます。
- ESP はホストのカーネルの xfrm に頼ります。Linux と、WSL2 を使う Windows の Docker Desktop では通りました。macOS の Docker Desktop とクラウドの環境では確かめていません。要件の「ホスト固有のネットワーク設定に依存しない」を、既定の構成で崩さないためです。
- 実際の VoLTE の端末は ESP を使います（GSMA IR.92 の IMS-AKA と sec-agree）。この動きは、オーバーライド用の構成で有効にすれば見られます。既定にしなくても学べるので、既定を平文のままにする方を採ります。

手順書（`docs/guide/{en,ja}/volte.md`）は、有効にする手順、キャプチャの読み方、ESP が動く環境を、学習者向けに書きます。

## 秘匿までかける構成

ESP に秘匿までかける構成を、`deploy/esp/esp.yaml` の上に重ねる 1 つのファイル（`deploy/esp/encryption.yaml`）にしました。既定と、暗号化を null にした構成は、今までのままです。

| 確かめたこと | 結果 |
| --- | --- |
| 秘匿をかけるかを誰が決めるか | P-CSCF です。TS 33.203 5.1.3 の項目 2 が、IMS 固有の暗号化を使うかを P-CSCF が決めるものとし、項目 1 は UE に、暗号化アルゴリズムを必ず提示するよう求めています。7.2 では、P-CSCF が自分の一覧のうち UE も対応している最初の組み合わせを選び、UE が秘匿のアルゴリズムを示さなかったときは、方針に従って null を選ぶか手順を中断します。秘匿をかけない設定の P-CSCF は、Security-Server に暗号化アルゴリズムを入れません（7.2）。6.2 は、P-CSCF の運用方針が求めるときに ESP が秘匿をかけるものとしています。そこで、方針を P-CSCF の設定（`sec_agree.esp.confidentiality`）に置きました。UE の設定は増やしていません。ESP をかける UE は aes-cbc も提示し、ESP をかけない UE は提示しません。何を提示しても暗号化しないためです。 |
| `ealg` に使える値 | V20.0.0 の Annex H では `aes-cbc`、`aes-gcm`、`aes-gcm-us`、`null` です。`des-ede3-cbc` は削除されています。`aes-gcm` と `aes-gcm-us` は RFC 4106 の AES-GCM で、完全性チェック値は 16 オクテット、salt の作り方が違います。この 2 つは `alg=null` とだけ組み合わせます。Annex H は `hmac-sha-1-96` と `aes-cbc` を、Annex I は `aes-cbc` と `aes-gcm` を推奨していないと書いています。つまり標準が推奨するのは `alg=aes-gmac-us` か `alg=hmac-sha2-256-128`、`ealg` は `aes-gcm-us` か `null` です。 |
| アルゴリズムの決め方の委譲先 | TS 33.203 7.1 は、暗号化アルゴリズムをどう決めるかを TS 33.210 5.3.3 に委ね、Annex H で示せるものだけを対象にします。5.3.3 は RFC 8221 の適合条件に従うよう求め、RFC 8221 の 5 章では鍵の長さが 128 ビットの AES-CBC が MUST です。さらに RFC 8221 の 3 章は、鍵交換のプロトコルを使わずに手動で鍵を決める使い方で、AES-GCM を含むカウンタモードのアルゴリズムを使ってはならないとし、その使い方に向く MUST の暗号化アルゴリズムは AES-CBC だけだと書いています。IMS-AKA のアソシエーションは手動で鍵を決めるものです（Annex H の "semi-manually keyed IPsec"）。つまり Annex H と Annex I の「推奨しない」と、7.1 が委ねた先の要求は、`aes-cbc` について逆を向いています。`aes-gcm-us` が SA ごとに salt を変えるのは、この危険への 3GPP の答えだと読めます。 |
| 選んだ `ealg` | `aes-cbc` にしました。推奨されていない値であることは手順書にも書いています。理由は 4 つです。上の行の委譲先で MUST であり、手動で鍵を決める使い方に残された 1 つであること、今の完全性のアルゴリズム（HMAC-SHA2-256-128）をそのまま横に残せること、鍵が CK そのもので導出が要らないこと（Annex I）、Wireshark の ESP の設定に `AES-CBC [RFC3602]` があり、復号の手順を学習者に見せられることです。AES-GCM にすると、完全性のアルゴリズムを `null` に変え、salt を FC = 0x59 の鍵導出関数で作り、`aes-gcm-us` では SA ごとに 2 ビットを XOR する処理も要ります。Wireshark の ESP の設定にある AES-GCM の項目は、完全性チェック値の長さごとに分かれていて、版によって名前が変わる恐れもあります。推奨される組み合わせを選ぶなら、この構成とは別に追加することになります。 |
| 鍵の導出 | Annex I は、AES-CBC（RFC 3602、鍵の長さは 128 ビット）のとき CK_ESP = CK_IM とします。CK が 16 バイトなので、広げる処理はありません。IK_ESP は今までどおり、HMAC-SHA2-256-128 のための TS 33.220 Annex B.2.0 の鍵導出関数で作ります。6.2 と 6.3 は、CK_ESP と IK_ESP が 2 組 4 本のアソシエーションで同じだとしています。 |
| カーネルへの入れ方 | state の `enc` に `cbc(aes)` と CK_ESP を渡します。暗号化が null のときは、同じ引数が `ecb(cipher_null)` と空の鍵でした。ほかは変わりません。CK_ESP は 32 桁の 16 進数なので、ログの鍵を隠す処理（`redact`）がそのまま当たります。 |
| 学習者への鍵の渡し方 | P-CSCF が、作ったアソシエーションを Wireshark の ESP SAs の表の行としてファイルに書き足します（`sec_agree.esp.wireshark_sa_file`）。書き出す先はキャプチャの置き場で、ファイルを指定した構成だけが書きます。試験用の加入者の鍵だけが入ります。ほかに 3 つの案を考えました。ログに鍵を出す案は、鍵をログから隠す今の作りと逆になるのでやめました。1 行にワイルドカードを使って全部の SA をまとめる案は、Wireshark がアドレスと SPI の合う最初の行だけを使うので、加入者が 2 人以上だと 2 人目に違う鍵を渡してしまいます。キャプチャの中の 401（S-CSCF から P-CSCF へ）にある `ik` と `ck` から学習者自身が鍵を導く案は、鍵導出関数を手動で回すツールが要ります。この案は手順書で、鍵の出どころの説明として残しました。 |
| Wireshark の表の形 | `"IPv4","<src>","<dst>","0x<spi>","AES-CBC [RFC3602]","0x<CK_ESP>","HMAC-SHA-256-128 [RFC4868]","0x<IK_ESP>"` です。項目は、プロトコル、2 つのアドレス、SPI、暗号化アルゴリズムとその鍵、完全性のアルゴリズムとその鍵の順です。Wireshark 4.6.9 の `packet-ipsec.c` には、このあとに SN の長さと ESN の上位ビットの 2 項目もありますが、既定値（`32-bit` と `0`）があるので省けます。アルゴリズムの名前と、最初に合った行だけを使うことも、同じ `packet-ipsec.c`（`esp_encryption_type_vals`、`esp_authentication_type_vals`、`get_esp_sa`）で確かめました。 |
| Go の試験（この環境） | 通ります。transform の引き当て、CK_ESP、ESP SAs の表の行、鍵のファイル、Security-Client と Security-Server の提示と選択を `internal/ipsec`、`internal/ims`、`internal/pcscf`、`internal/ue`、`internal/config` の試験で確かめます。 |
| カーネルと Wireshark での動作（この環境） | 確かめられません。Docker が無いので、`cbc(aes)` の state をカーネルに入れることも、tshark に復号させることもできていません。CI の `e2e-esp-encryption` のジョブが確かめます。 |

## カーネルで分かったこと

CI の実行と、xfrm を持たないカーネルでの `ip` の試しで分かったことです。コマンドの形は、ここに書いた形に直しました。

| 分かったこと | 直し方 |
| --- | --- |
| `ip -batch` の各行は `ip` のコマンドそのもので、オブジェクトの名前から始まります。`state add ...` とだけ書くと `Object "state" is unknown` で失敗します。 | 各コマンドを `xfrm` から書きます。すべてのコマンドが `xfrm state` か `xfrm policy` で始まることを試験で確かめます。 |
| `ip` は `state update` を XFRM_MSG_UPDSA として送ります。カーネルはその SPI の state が無ければ ESRCH を返すので、新しい SPI を update で作ることはできません。 | state は `add` で作ります。同じ SPI の state が残っていると `add` は失敗するので、その SPI の `deleteall` を前に置きます。policy の `update` は、無ければ作るので、そのままにします。 |
| `enc ecb(cipher_null) 0x` の `0x` は、iproute2 では 2 文字の鍵として読まれます。16 進として読むのは 2 文字より長いときだけです。 | 空の引数を渡します。`ip -batch` が引用符の中の空文字列を空の引数にすることは、`link show dev ""` の出力で確かめました。 |
| `state deleteall src A dst B proto esp` は、その 2 つのアドレスの間の ESP の state をすべて消します。再登録の途中では、新しい組まで消えます。 | state は SPI ごとに消します。 |
| `ip -force -batch` は、最初に失敗したコマンドで止まります。`ip` は rtnl の失敗で `exit(2)` するためで、`-force` は効きません。 | 失敗しうるコマンドを並べません。消すときは `deleteall` を使います。これは消すものが無くても成功します。 |
| 1 回の `ip -batch` の中では、最初の `deleteall` しか効きません。8 つの `policy deleteall` を渡すと 1 つだけ消えました。`ip` が dump と delete に同じ netlink のソケットを使うためと見られます。 | コマンドを 1 つずつ実行します。消すときは最後まで続け、失敗はログに書きます。 |
| policy のコマンドは、xfrm の ESP が無いカーネルでも通ります。 | 生成したコマンドをそのまま実行し、8 つの policy が入り、`deleteall` で 8 つとも消えることを確かめました。state の方は `Requested type not found`（カーネルに ESP の xfrm が無い）までで、構文は通ります。 |
| Wireshark は、ESP の中の TCP を SIP として読むのに手がかりが要ります。SIP が登録されているのはポート 5060 だけです。 | キャプチャの確認と手順書のコマンドに `-d tcp.port==5062,sip -d tcp.port==5064,sip` を付けます。 |
| `limit time-hard` は、state を追加した時刻から数えます（`xfrm_timer_handler` が `lft.hard_add_expires_seconds` に `curlft.add_time` を足します）。state の update は限度を置き換えますが、この時刻は置き換えません（`xfrm_state_update` は `lft` だけをコピーします）。登録を更新しても、寿命は最初の認証のときのままです。 | 寿命をカーネルに渡すのをやめました。TS 33.203 7.1 NOTE 4 と 7.4 が、寿命を SIP のアプリケーションに任せています。P-CSCF は UE ごとにタイマーを 1 つ持ち、set を入れ替えるときにそのタイマーも入れ替えます。 |
| policy にも `limit time-hard` を付けていたので、登録が続いているのに policy だけが消えていました。`ip xfrm policy update ... limit time-hard 3` で確かめました。 | 同じく、寿命を渡しません。policy は、set を消すときと、次の set で上書きするときに動きます。 |
| 1 つの UE の新旧の set は同じポートに結び付くので、selector で消す policy の削除は、入れ替わった新しい set の policy まで消します。 | set を入れ替えるときは state だけを消し、policy は新しい set の `update` に上書きさせます。タイマーは set ごとなので、古い set のタイマーが新しい set を消すこともありません。 |

## 残っていること

- ノードが落ちて立ち上がり直すと、前の実行が入れた state と policy がカーネルに残ります。カーネルはプロセスより長く生きるためです。UE が登録し直すと policy は上書きされ、state は SPI ごとに消されますが、前の実行の SPI の state はそのまま残ります。全体を消す `ip xfrm state flush` は、同じ netns のほかの用途まで消すので使いません。
- UE ごとのタイマーは 1 つのプロセスの中にあります。アソシエーションもそのホストのカーネルにしかないので、この 2 つは同じ場所にあります（`SecurityAssociations.PCSCF`）。
- コンテナごと作り直した P-CSCF は、共有した保存先に SA の表が残っていても、カーネルにアソシエーションを復元しません。`deploy/esp` と `store: kind: valkey` を組み合わせて確かめると、作り直したあとの INVITE は ESP 無しで UE に届き、UE のカーネルが破棄し (`XfrmInTmplMismatch`)、発信側には 32 秒後に 504 が返りました。UE が登録し直すと着信できます。同じ鍵の state と policy を手で入れ直すと、シーケンス番号が 1 に戻るので、UE のカーネルが 8 個のパケットを破棄し (`XfrmInStateSeqError`)、着信は 18 秒遅れてつながりました。復元するには、`ip xfrm state` の `replay-seq` と `replay-oseq` にあたる値を、パケットが通るたびに保存先へ書く必要があります。TS 33.203 6.3 が求めるリプレイ防止を弱める作りになるので、鍵だけの復元も入れません。

## 採らなかった案

401 で常に AKAv2-SHA-256 と AKAv1-MD5 の両方を出す案は採りませんでした。TS 24.229 5.4.1.2.1A の項目 1 c に反し、AKAv1-MD5 しか話さない SIPp が、自分の読めない challenge を先に受け取ることになるためです。SIPp が WWW-Authenticate を 2 つ受けたときにどう振る舞うかは、確かめていません。

RFC 4169 の 4.1 章は両方の版を出すことを避けるよう勧めています。弱い版を選ばせる攻撃を受けるためです。algorithm を指定してきた REGISTER にその 1 つだけを返す形は、この勧めにも沿います。

IPsec の SA の鍵は AKAv2 でも IK と CK のままにします。TS 33.203 は 6.1.1 で IK と CK を P-CSCF に渡し、6.2 と 6.3 で、その鍵を伸ばして ESP の鍵（CK_ESP、IK_ESP）を作ります（伸ばし方は Annex I）。RFC 4169 の 2.2 章は AKAv2 では IK と CK をそのまま別の用途に使わず、IK' と CK' を作るよう求めていますが、TS 33.203 には IK' と CK' の記述がありません。3GPP の仕様に従います。
