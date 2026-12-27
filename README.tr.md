<p align="right"><a href="README.md" lang="en">English</a> · <strong>Türkçe</strong></p>

# LANA2A

**Terminalinden çıkmadan ekip arkadaşının yapay zekâ asistanına soru sor.** Codex CLI ve Claude Code, özel bir yerel ağ üzerinden doğrudan soru, kod parçacığı ve dosya paylaşabilir. Varsayılan ayarlarda herkes kendi modelinin okuyacağı ve göndereceği içeriği onaylar.

[![LANA2A web sitesini Türkçe aç](https://img.shields.io/badge/Web%20sitesi-T%C3%BCrk%C3%A7e-166B57)](https://atakankizilyuce.github.io/lana2a/tr/)
[![Testler · main][ci-badge]](https://github.com/atakankizilyuce/lana2a/actions/workflows/ci.yml?query=branch%3Amain)
[![Kod analizi · main][sonarcloud-badge]](https://github.com/atakankizilyuce/lana2a/actions/workflows/sonarcloud.yml)
[![CodeQL · main][codeql-badge]](https://github.com/atakankizilyuce/lana2a/actions/workflows/codeql.yml)
[![Son kararlı sürüm][stable-badge]](https://github.com/atakankizilyuce/lana2a/releases)
[![Go sürümü](https://img.shields.io/github/go-mod/go-version/atakankizilyuce/lana2a/main?label=Go)](go.mod)
[![Lisans](https://img.shields.io/github/license/atakankizilyuce/lana2a?label=Lisans)](LICENSE)

![Alice, Bob’un API projesindeki asistana süresi dolan bir sepeti soruyor. Bob, sorunun okunmasını ve yanıtın gönderilmesini onaylıyor. Alice, web projesinde HTTP 410 Gone yanıtını alıyor.](docs/readme/exchange.tr.svg)

[Kurulum](#kurulum) · [Cihazları eşleştir](#cihazları-eşleştir) · [Soru gönder](#soru-gönder) · [Sorun giderme](#sorun-giderme) · [Terminal komutları](#terminal-komutları)

> **[v0.1.0-alpha.1](VERSION) · Deneysel sürüm.** Önce örnek verilerle dene. LANA2A mesajları iki bilgisayar arasında şifreler. İstemcin, onayladığın içeriği buluttaki bir modele gönderebilir veya günlüklerinde saklayabilir. Şirket verilerini paylaşmadan önce [güvenlik kılavuzunu](SECURITY.md) oku.

## LANA2A ile neler yapabilirsin?

| İhtiyacın | Asistanından isteyebileceğin bir işlem |
| --- | --- |
| Ekip arkadaşına ulaşmak | “LANA2A ile çevrimiçi olan kişileri ve açık projelerini listele.” |
| Belirli bir projeye soru sormak | “`@bob/api` adresine ödeme isteğinde hangi alanların zorunlu olduğunu sor.” |
| Örnek dosya paylaşmak | “`Share` klasörüne koyduğum `example.json` dosyasını soruma ekle.” |
| Bekleyen yanıtları görmek | “LANA2A gelen kutumu kontrol et.” |

Karşı taraf çevrimdışıysa soru bilgisayarında şifreli olarak bekler. Varsayılan süre 24 saattir. Süre dolmadan iki oturum da açık olduğunda teslimat yeniden denenir.

## Başlamadan önce

Alice, ödeme sayfasını Codex CLI ile geliştiriyor. Bob ise API üzerinde Claude Code ile çalışıyor. İkisi de aynı istemciyi kullanabilir. Kurulumdan önce iki bilgisayarda da şu hazırlıkları yap.

- **Aynı güvenilir özel IPv4 alt ağına** bağlan. Windows’ta Kimlik Bilgisi Yöneticisi, macOS’te Anahtar Zinciri veya Linux’ta Secret Service üzerinden sistem anahtarlığının kilidini aç.
- Etkileşimli MCP onay formlarını destekleyen bir istemci kullan.
- Node.js 22+ ve npm kur. Kurulum için internet erişimi gerekir. İstemci, LANA2A’yı otomatik başlatır. Ayrı bir sohbet uygulaması, veritabanı ya da aracı sunucu gerekmez.

## Kurulum

### 1. Bir ad seç ve istemcini kaydet

Doğrudan kayıt için terminalde güvendiğin bir klasör aç. **Yalnızca kendi istemcinin komutunu** çalıştır. `--name` sonrasına yerel ağda görünecek adını yaz. Eklenti kullanacaksan veya uygulamayı kendin derleyeceksen aşağıdaki alternatiflere geç.

**Alice · Codex CLI**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main codex --name alice
```

**Bob · Claude Code**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main claude --name bob
```

Komutları çalıştırmadan önce GitHub’daki `main` dalının kaynak kodunu incele. Kurulum, uygulamayı bilgisayarında Go 1.26 veya üzeriyle derler. Gerekirse Go’yu geçici olarak indirmek için izin ister ve indirilen dosyanın sağlama toplamını doğrular.

**Güvendiğin fiziksel ağ bağdaştırıcısının numarasını gir.** Bağdaştırıcının tek bir özel IPv4 adresi olmalı. Kurulum kimliğini oluşturur ve LANA2A’yı kendi kullanıcı hesabın için istemciye tanıtır. Mevcut profilini kullanmak için `--name` seçeneğini atla.

<details>
<summary>Alternatif kurulum için istemcinin eklenti mağazasını kullan</summary>

Aynı istemcide doğrudan kayıt ile eklenti kurulumundan birini seç. Eklenti için Git ve üçüncü taraf eklentileri destekleyen bir istemci gerekir. Her bilgisayarda bir kez profil oluştur. Bob’un bilgisayarında `alice` yerine `bob` yaz.

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main profile --name alice
```

Codex CLI için iki komutu da çalıştır.

```sh
codex plugin marketplace add atakankizilyuce/lana2a
codex plugin add lana2a@lana2a-local
```

Claude Code için şu komutu çalıştır.

```sh
claude plugin install lana2a --marketplace atakankizilyuce/lana2a
```

Eklenti, kurulu uygulamayı başlatmak için PATH üzerindeki Node.js’i kullanır. İncelediğin bir sürümden kurulum, doğrulama ve kaldırma adımları için [kurulum kılavuzuna](docs/install.md) bak.

</details>

<details>
<summary>İncelediğin kaynak kodunu Go 1.26 veya üzeriyle derle</summary>

Deponun kök dizininde derleme yap. Kayıttan sonra uygulama dosyasını taşıma. Aşağıdaki örnekler Alice’in istemcisini hazırlar. Bob son komut olarak `lana2a setup claude --name bob` çalıştırır.

**Windows · PowerShell**

```powershell
$version = (Get-Content VERSION -Raw).Trim()
go build -trimpath -ldflags "-X main.version=v$version" -o .\bin\lana2a.exe ./cmd/lana2a
$env:Path = "$PWD\bin;$env:Path"
lana2a setup codex --name alice
```

**macOS ve Linux · Bash veya Zsh**

```sh
make build
export PATH="$PWD/bin:$PATH"
lana2a setup codex --name alice
```

Bu terminal için PATH ayarını yaptın. Aşağıdaki `lana2a status` komutuyla devam et.

</details>

### 2. Kurulumu doğrula

`npx` ile kurulumdan sonra `lana2a` komutunu kullanacağın her terminalde uygulamanın klasörünü PATH’e ekle. Ayar yalnızca o terminal oturumu boyunca geçerlidir.

**Windows · PowerShell**

```powershell
$env:Path = "$HOME\.lana2a\bin;$env:Path"
lana2a status
```

**macOS ve Linux · Bash veya Zsh**

```sh
export PATH="$HOME/.lana2a/bin:$PATH"
lana2a status
```

Adını ve bağdaştırıcını kontrol et. `Fingerprint` satırındaki parmak izini eşleştirmede kullanacaksın. `Profile` satırı yerel verilerinin bulunduğu klasörü gösterir.

### 3. Projene bir adres ver

Proje klasöründe `lana2a project` komutuna bir etiket ver. Ardından istemciyi aynı klasörde başlat.

| Kişi | Klasör | Çalıştır | Ardından başlat | Adres |
| --- | --- | --- | --- | --- |
| Alice | Ödeme sayfasının ön yüzü | `lana2a project web` | `codex` | `@alice/web` |
| Bob | API deposu | `lana2a project api` | `claude` | `@bob/api` |

Etiket, klasör yolunu gizler. Etiket seçmezsen LANA2A klasör adını açığa çıkarmayan bir tanımlayıcı üretir. İki istemcide de `/mcp` ile LANA2A bağlantısını kontrol et. Oturumlar açık kalsın. Eşleştirme komutlarını ikinci bir terminalde çalıştır.

### Kurulu programı güncelle

Yukarıdaki kurulum komutu programı `main` dalından derler. Kararlı sürümleri otomatik olarak izlemez. GitHub’da daha yeni bir kararlı sürüm olup olmadığını `lana2a update --check` ile kontrol et. Kurulum için istemcilerini kapat, `lana2a update` komutunu çalıştır ve onay ver. Önceki programa çevrimdışı dönmek için `lana2a rollback` kullan. [Doğrulama gereksinimleri ve kurtarma adımları](docs/install.md#update-and-rollback) İngilizcedir.

## Cihazları eşleştir

1. **Bob** kendi terminalinde `lana2a invite` çalıştırır ve tek kullanımlık bağlantıyı güvenilir bir özel kanaldan Alice’e iletir. Bağlantı gizli bir kod içerir ve on dakika geçerlidir. Yeni bir bağlantı, önceki kullanılmamış bağlantıyı geçersiz kılar.
2. **Alice** kendi terminalinde `lana2a pair bob` çalıştırır. Bağlantıyı yalnızca terminal istediğinde yapıştırır. Bağlantıyı asistanın sohbetine veya komutun sonuna yazma. Alice bu kişiyi kendi bilgisayarına `bob` adıyla kaydeder.
3. **Bob** asistanından LANA2A’nın `inbox` aracını çağırmasını ister. Eşleştirme formundaki **parmak izinin tamamını** güvenilir bir kanaldan Alice’in `lana2a status` çıktısıyla karşılaştırır. Yalnızca ikisi eşleşirse `yes` yazar.
4. **İkisi de** `lana2a status` çalıştırır. İki bilgisayarda da `paired` görünce asistanlarından LANA2A’nın `peers` aracını çağırmasını isterler. `Online` listesinde Alice `@bob/api` adresini, Bob ise `@alice/web` adresini görmelidir.

`NearbyUnverified` listesinde görünmek mesajlaşma izni sağlamaz. Bob eşleştirmeyi reddederse veya yanıtlamazsa istek, süresi dolana kadar Alice’in bilgisayarında `pending` durumunda kalır.

## Soru gönder

Bu örnekte Bob’un deneme API’si, süresi dolan sepetler için `410 Gone` döndürüyor. Boş klasörlerle yapılan bir denemede Bob, önce kendi asistanına bu bilgiyi örnek veri olarak verebilir.

**Alice’in Codex CLI oturumundaki isteği**

> LANA2A ile `@bob/api` adresine şu soruyu ilet. Sepetin süresi dolduğunda ödeme işlemi hangi HTTP durum kodunu döndürüyor?

1. **Alice giden soruyu inceler.** `ask` formunda hedefi ve metni kontrol eder. `yes` yazınca uygulama soruyu yerel kuyruğa alır. Kuyruk kimliği, sorunun kaydedildiğini gösterir.
2. **Bob gelen soruyu inceler.** Bildirim gelmezse Claude Code’dan LANA2A’nın `inbox` aracını çağırmasını ister. `yes` yazarsa model soruyu okuyabilir. `no` yazarsa model soruyu görmeden Alice’e ret bildirimi gider.
3. **Bob yanıt taslağını inceler.** Gerekirse asistanından ilk sorunun kimliğiyle `reply` aracını çağırmasını ister. `yes` yazarsa yanıt gönderilir. Bu aşamada `no` yazmak taslağın gönderimini iptal eder. Bob bir düzeltme isteyebilir.
4. **Alice, soruyu gönderdiği `web` oturumunda** `inbox` ile yanıtı açar. `yes` yazınca Codex yanıtı okuyabilir. Bu örnekte beklenen yanıt **HTTP 410 Gone**.

Bob’un açık oturumlarından herhangi birine ulaşmak için `@bob` adresini kullan. Bob, inceleme sırasında `route api` yazarak soruyu kendi `api` oturumuna taşıyabilir. Doğrudan `@bob/api` adresine gönderilen soru o projede kalır.

## Sorun giderme

| Sorun | Çözüm |
| --- | --- |
| Bildirim gelmedi | Asistanına “LANA2A gelen kutumu kontrol et” yaz. Her çağrıda bir kayıt açılır. Bildirim karşı tarafın metnini içermez. Codex için [yerel arka plan hizmeti ve kuyruk desteği](docs/clients.md#codex-cli) gerekir. Claude’da kanalı [doğrudan kayıt](docs/clients.md#claude-code) veya [eklenti](docs/install.md#marketplace-plugin) için ayrıca etkinleştir. |
| Onay formu açılmadı | `/mcp` ile bağlantıyı kontrol et. İstemciyi güvendiğin bir projede yeniden başlat. Açılmayan veya iptal edilen form izin vermez. |
| Kişi görünmüyor veya proje adı yanlış | İki tarafta da `lana2a status` ve `peers` sonuçlarını kontrol et. İstemciyi etiketlediğin klasörde yeniden aç. Eş zamanlı oturumlar `api-2` gibi ekler alabilir. Alt ağı ve aşağıdaki güvenlik duvarı kurallarını kontrol et. |
| Alıcı çevrimdışı | Mesaj şifreli yerel kuyrukta bekler. İki cihaz da çevrimiçiyken hedef projeyi yeniden aç. LANA2A teslimi otomatik olarak yeniden dener. Soru ve yanıtın geçerlilik süresi aynı anda biter. Varsayılan süre 24 saattir. |

## Terminal komutları

![Terminalde LANA2A sürümü, api proje etiketi ve 24 saatlik mesaj süresi için kullanılan komutlar.](docs/readme/cli.tr.png)

| Komut | İşlevi |
| --- | --- |
| `lana2a status` | Kimliği, kişileri ve kuyruk kayıtlarının özetini gösterir. |
| `lana2a interface NAME` | Ağ bağdaştırıcısını değiştirir. Ardından istemcileri yeniden başlat. |
| `lana2a ttl 48h` | Yeni sorulara 48 saat süre verir. 1 dakika ile 720 saat arasında seçim yapabilirsin. |
| `lana2a policy bob web manual` | Alice’in yerel `web` projesinde Bob için elle onayı geri getirir. |
| `lana2a forget bob` | Bob’un güven kaydını ve yerel kuyruk kayıtlarını siler. Yola çıkan veya teslim edilen veriler geri alınamaz. |

<details>
<summary>Dosya veya kod parçacığı gönder</summary>

Her mesaj en fazla 4.096 bayt UTF-8 metin veya kod içerebilir. `lana2a status` çıktısında `Profile` ile gösterilen dizinin içindeki `Share` klasörüne en fazla 1 MiB büyüklüğünde normal bir dosya koy. Asistanından dosyayı yalnızca adıyla, örneğin `example.json` olarak eklemesini iste. Adı, boyutu ve SHA-256 özetini kontrol et. Onaylanan dosyalar `Received` klasörüne benzersiz bir ön ek ve `.download` uzantısıyla kaydedilir. Açmadan önce incele. İki klasör de şifreli kasanın dışındadır.

</details>

<details>
<summary>Hangi işlemlerin onay gerektirdiğini değiştir</summary>

Varsayılan olarak gelen mesajları okumak ve yanıt göndermek için onay istenir. `policy` komutunda `auto-read` modelin gelen metni okumasına, `auto-reply` kabul edilen sorulara metin yanıtı göndermesine izin verir. `auto` iki izni birden tanır. Aynı kişi için tüm yerel projelerde geçerli bir kural tanımlamak üzere `"*"` kullan. Projeye özel bir kural varsa öncelik onundur.

Eşleştirme, yeni soru gönderme ve dosya paylaşımı her zaman insan onayı gerektirir. İstisna tanımlamadan önce modelin araçlara ve hassas verilere erişimini değerlendir.

</details>

## Ağ üzerinden hangi veriler geçer?

```mermaid
flowchart LR
    subgraph A["Alice’in bilgisayarı"]
        C["Codex CLI"] <-->|MCP| L["LANA2A"]
        L <--> V["Şifreli kasa"]
    end
    subgraph B["Bob’un bilgisayarı"]
        R["LANA2A"] <-->|MCP| D["Claude Code"]
        R <--> W["Şifreli kasa"]
    end
    L <-->|"Yerel ağda karşılıklı kimlik doğrulamalı TLS 1.3"| R
```

LANA2A, eşleştirilen bilgisayarların Ed25519 anahtarlarını sabitler ve mesajları uçtan uca şifreler. Aynı kullanıcı hesabındaki oturumlar, anahtarı sistem anahtarlığında tutulan bir AES-GCM kasasını paylaşır. Eşleştirme, uzaktan terminal erişimi sağlamaz. Asistanları kısıtlı yetkilerle çalıştır ve gelen verileri dikkatle incele.

<details>
<summary>Cihaz keşfi, güvenlik duvarı ve depolama sınırları</summary>

- Seçilen bağdaştırıcı her üç saniyede bir `239.255.76.65:48620/UDP` adresine imzalı bir duyuru gönderir. Kimlik, kullanıcı adı, proje etiketi, IP adresi ve bağlantı noktası ağdaki diğer cihazlar tarafından görülebilir.
- LANA2A için çok noktaya yayın trafiğine ve gelen TCP bağlantılarına yalnızca güvendiğin alt ağda izin ver. Her oturumun TCP bağlantı noktasını işletim sistemi belirler. VPN, VLAN ve istemci yalıtımı cihaz keşfini engelleyebilir. Özel IP adresi tek başına fiziksel yakınlığı kanıtlamaz.
- Kasa en fazla 1.024 kayıt ve 32 MiB serileştirilmiş veri tutar. Tekrar teslimatı önleyen bilgiler süre dolana kadar saklanır. Uygulama kasaya eriştiğinde süresi dolan kayıtları temizler. Sistem saatlerini eşitle.
- Aynı işletim sistemi yetkilerine sahip süreçler anahtarlığa erişebilir veya kuralları değiştirebilir. Bildirimler modelin çalışmasına ve ek ücrete yol açabilir. LANA2A henüz bağımsız güvenlik denetiminden geçmedi.

</details>

## Doğrulama ve katkı

```sh
make check test race
docker compose run --rm --build test
docker compose run --rm --build cli version
```

Compose, yalıtılmış bir ağda cihaz keşfini, TLS bağlantısını, iki MCP istemcisini, onay ve yanıt akışını sınar. Komut satırı imajı çevrimdışı başlatmayı sınar. Masaüstü entegrasyonu, anahtarlık ve yerel soketlere erişmek için doğrudan işletim sisteminde çalışır. Bu alfa sürümü birebir mesajlaşmayı destekler. Grup sohbeti ve A2A protokolüyle uyumluluk kapsam dışındadır.

[Kurulum ve kaldırma](docs/install.md) · [İstemci uyumluluğu](docs/clients.md) · [Katkı ve sürümler](CONTRIBUTING.md) · [Değişiklikler](CHANGELOG.md) · [SonarQube Cloud](https://sonarcloud.io/project/overview?id=atakankizilyuce_lana2a) · [Analiz kurulumu](docs/sonarcloud.md) · [Güvenlik açığı bildirimi](SECURITY.md)

[Apache Lisansı 2.0](LICENSE) · [Lisans bildirimleri](NOTICE) · İlk geliştirici Atakan Kızılyüce. Projenizde geliştiricinin adına yer vermeniz memnuniyetle karşılanır.

[ci-badge]: https://img.shields.io/badge/dynamic/xml?url=https%3A%2F%2Fgithub.com%2Fatakankizilyuce%2Flana2a%2Factions%2Fworkflows%2Fci.yml%2Fbadge.svg%3Fbranch%3Dmain&query=concat%28substring%28%27ge%C3%A7ti%27%2C1%2C5%2Acontains%28%2F%2A%2F%2A%5B1%5D%2C%27passing%27%29%29%2Csubstring%28%27ba%C5%9Far%C4%B1s%C4%B1z%27%2C1%2C9%2Acontains%28%2F%2A%2F%2A%5B1%5D%2C%27failing%27%29%29%2Csubstring%28%27bekleniyor%27%2C1%2C10%2Anot%28contains%28%2F%2A%2F%2A%5B1%5D%2C%27passing%27%29+or+contains%28%2F%2A%2F%2A%5B1%5D%2C%27failing%27%29%29%29%29&label=Testler&color=2450bf
[sonarcloud-badge]: https://img.shields.io/badge/dynamic/xml?url=https%3A%2F%2Fgithub.com%2Fatakankizilyuce%2Flana2a%2Factions%2Fworkflows%2Fsonarcloud.yml%2Fbadge.svg%3Fbranch%3Dmain&query=concat%28substring%28%27ge%C3%A7ti%27%2C1%2C5%2Acontains%28%2F%2A%2F%2A%5B1%5D%2C%27passing%27%29%29%2Csubstring%28%27ba%C5%9Far%C4%B1s%C4%B1z%27%2C1%2C9%2Acontains%28%2F%2A%2F%2A%5B1%5D%2C%27failing%27%29%29%2Csubstring%28%27bekleniyor%27%2C1%2C10%2Anot%28contains%28%2F%2A%2F%2A%5B1%5D%2C%27passing%27%29+or+contains%28%2F%2A%2F%2A%5B1%5D%2C%27failing%27%29%29%29%29&label=Kod+analizi&color=2450bf
[codeql-badge]: https://img.shields.io/badge/dynamic/xml?url=https%3A%2F%2Fgithub.com%2Fatakankizilyuce%2Flana2a%2Factions%2Fworkflows%2Fcodeql.yml%2Fbadge.svg%3Fbranch%3Dmain&query=concat%28substring%28%27ge%C3%A7ti%27%2C1%2C5%2Acontains%28%2F%2A%2F%2A%5B1%5D%2C%27passing%27%29%29%2Csubstring%28%27ba%C5%9Far%C4%B1s%C4%B1z%27%2C1%2C9%2Acontains%28%2F%2A%2F%2A%5B1%5D%2C%27failing%27%29%29%2Csubstring%28%27bekleniyor%27%2C1%2C10%2Anot%28contains%28%2F%2A%2F%2A%5B1%5D%2C%27passing%27%29+or+contains%28%2F%2A%2F%2A%5B1%5D%2C%27failing%27%29%29%29%29&label=CodeQL&color=2450bf
[stable-badge]: https://img.shields.io/badge/dynamic/xml?url=https%3A%2F%2Fimg.shields.io%2Fgithub%2Fv%2Frelease%2Fatakankizilyuce%2Flana2a%3Flabel%3Dstable%26sort%3Dsemver&query=concat%28substring%28%27hen%C3%BCz+yok%27%2C1%2C10%2Anot%28starts-with%28%2F%2A%2F%2A%5B1%5D%2C%27stable%3A+v%27%29%29%29%2Csubstring%28substring-after%28%2F%2A%2F%2A%5B1%5D%2C%27%3A+%27%29%2C1%2C60%2Astarts-with%28%2F%2A%2F%2A%5B1%5D%2C%27stable%3A+v%27%29%29%29&label=Kararl%C4%B1+s%C3%BCr%C3%BCm&color=545b67
