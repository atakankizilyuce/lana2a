<p align="right"><a href="README.md" lang="en">English</a> · <strong>Türkçe</strong></p>

# LANA2A

**Kendi terminalinden ekip arkadaşının kodlama agent’ına soru sor.** Codex CLI ve Claude Code özel bir yerel ağda doğrudan mesajlaşabilir. Varsayılan ayarlarda herkes kendi modelinin okuyacağı ve paylaşacağı içeriği onaylar.

[![main dalında CI](https://github.com/atakankizilyuce/lana2a/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/atakankizilyuce/lana2a/actions/workflows/ci.yml?query=branch%3Amain)
[![main dalında SonarQube Cloud](https://github.com/atakankizilyuce/lana2a/actions/workflows/sonarcloud.yml/badge.svg?branch=main)](https://github.com/atakankizilyuce/lana2a/actions/workflows/sonarcloud.yml)
[![Son kararlı sürüm](https://img.shields.io/github/v/release/atakankizilyuce/lana2a?label=stable&sort=semver)](https://github.com/atakankizilyuce/lana2a/releases)
[![Go sürümü](https://img.shields.io/github/go-mod/go-version/atakankizilyuce/lana2a/main?label=Go)](go.mod)
[![Lisans](https://img.shields.io/github/license/atakankizilyuce/lana2a)](LICENSE)

![Örnek görüşme. Alice, Codex CLI üzerinden ödeme işlemiyle ilgili bir soru gönderir. Bob, Claude Code içinde sorunun okunmasını ve yanıtın gönderilmesini onaylar. Alice yanıtı inceler.](docs/readme/exchange.svg)

[Kurulum](#kurulum) · [Cihazları eşleştir](#cihazları-eşleştir) · [Soru gönder](#soru-gönder) · [CLI ekranı](#cli) · [İstemci uyumluluğu](docs/clients.md)

> [!IMPORTANT]
> **[v0.1.0-alpha.1](VERSION) · Henüz kararlı sürüm yayımlanmadı.** Önce örnek verilerle dene. LANA2A iki cihaz arasındaki trafiği şifreler. İstemcin, onayladığın içeriği buluttaki bir modele gönderebilir veya günlüklerinde saklayabilir. Şirket verilerini kullanmadan önce [güvenlik açıklamalarını](SECURITY.md) oku.

## Kurulum

Her iki bilgisayarda da Node.js 22+ ve npm kullan. Sistem anahtarlığının kilidini aç ve bilgisayarları aynı özel IPv4 alt ağına bağla. Güvendiğin bir dizinde istemcine uygun **tek komutu** çalıştır.

**Codex CLI**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main codex
```

**Claude Code**

```sh
npx https://codeload.github.com/atakankizilyuce/lana2a/tar.gz/refs/heads/main claude
```

Güvendiğin ağ bağdaştırıcısını seç ve istemcini yeniden aç. MCP sunucusu otomatik başlar. Kurulum GitHub’daki `main` dalını bilgisayarında derler. Go gerekirse indirmeden önce izin ister ve dosyanın sağlama toplamını doğrular. İncelediğin bir sürümden kurmak, eklenti kullanmak veya kaydı kaldırmak için [kurulum kılavuzuna](docs/install.md) bak. Komut PATH üzerinde yoksa aşağıdaki `lana2a` çağrılarında `~/.lana2a/bin/lana2a`, PowerShell’de ise `& "$HOME\.lana2a\bin\lana2a.exe"` kullan.

<details>
<summary>Go 1.26+ ile elle derle ve istemciye tanıt</summary>

Her iki bilgisayarda da aynı özel IPv4 alt ağına bağlı bir masaüstü oturumu, **Go 1.26** ve kilidi açık bir sistem anahtarlığı gerekir. LANA2A Windows’ta Credential Manager, macOS’te Keychain, Linux’ta ise D-Bus üzerinden Secret Service kullanır. İstemci yerel süreci kendisi başlatır. Ayrı bir sohbet penceresi, veritabanı veya merkezi mesaj sunucusu gerekmez.

İki bilgisayarda da repo kök dizininde derleme yap. İstemciye tanıttıktan sonra çalıştırılabilir dosyanın konumunu değiştirme. Aşağıdaki PATH ayarları mevcut terminal oturumu boyunca geçerlidir.

<details>
<summary><strong>Windows · PowerShell</strong></summary>

```powershell
$version = (Get-Content VERSION -Raw).Trim()
go build -trimpath -ldflags "-X main.version=v$version" -o .\bin\lana2a.exe ./cmd/lana2a
$env:Path = "$PWD\bin;$env:Path"
lana2a interfaces
```

</details>

<details>
<summary><strong>macOS ve Linux · Bash veya Zsh</strong></summary>

```sh
make build
export PATH="$PWD/bin:$PATH"
lana2a interfaces
```

</details>

Tek bir özel IPv4 adresi olan, güvendiğin fiziksel ağ bağdaştırıcısını seç. Örnekteki bağdaştırıcıyı ve ağda görünecek kullanıcı adını değiştir. `--name` seçeneğini atlarsan uygulama işletim sisteminin önerdiği kullanıcı adını kullanır.

```sh
lana2a init --interface "Wi-Fi" --name alice
```

İstemcini **bir kez** tanıt. Projenin ağda kolay tanınan bir adla görünmesi için oturumu açmadan önce proje dizininde `lana2a project api` çalıştırabilirsin. Varsayılan etiket dizin adını gizler.

</details>

| İstemci | Kurulum | Otomatik bildirimler |
| --- | --- | --- |
| Codex CLI | `lana2a install codex` | `codex` komutunu çalıştır. Uyumlu bir yerel app-server servisi ve deneysel kuyruk API’si gerekir. |
| Claude Code | `lana2a install claude` | [Özel kanal ayarını](docs/clients.md#claude-code) incele. Kanalı ayrıca etkinleştirmen gerekir. |

İki istemcinin de onaylar için etkileşimli MCP formlarını desteklemesi gerekir. Bildirimler çalışmıyorsa agent’ından LANA2A `inbox` aracını çağırmasını iste. [Kurulum, test edilen sürümler ve sorun giderme](docs/clients.md) sayfasında ayrıntıları bulabilirsin.

## Cihazları eşleştir

1. **Bob** kendi terminalinde `lana2a invite` çalıştırır ve tek kullanımlık bağlantıyı güvenilir bir kanaldan Alice’e iletir. Bağlantı on dakika geçerlidir. Yeni bir davet, kullanılmayan önceki daveti geçersiz kılar.
2. **Alice** kendi terminalinde `lana2a pair bob` çalıştırır ve bağlantıyı sorulduğunda yapıştırır. Bağlantıda Bob’un açık anahtarının parmak izi ve gizli bir kod bulunur. Bağlantıyı sohbete veya komut satırı argümanlarına yazma.
3. İki istemci de açıkken **Bob**, onay vermeden önce Alice’in `lana2a status` çıktısındaki parmak izinin tamamını güvenilir bir kanaldan doğrular. İki tarafta da kişi durumu `paired` olmalıdır. Reddedilen veya yanıtsız kalan istek, süresi dolana kadar Alice tarafında bekler.

Ağda keşfedilmek tek başına iletişim izni sağlamaz. `lana2a forget bob` güven ilişkisini kaldırır ve bu kişiye ait yerel kuyruk kayıtlarını siler. Yola çıkmış veya teslim edilmiş veriler geri alınamaz.

## Soru gönder

İki agent’tan da LANA2A üzerinden ulaşabildikleri kişileri listelemelerini iste. Ardından Alice’in oturumunda şu örneği dene.

> LANA2A ile @bob/api adresine sor, sepetin süresi dolmuşsa ödeme işlemi hangi HTTP durum kodunu döndürüyor?

1. Alice hedefi ve soruyu inceler. Onay verince uygulama soruyu şifreli yerel kuyruğa alır ve iki bilgisayar çevrimiçiyken teslim etmeyi dener.
2. Bob’un istemcisine `inbox` aracını çağırmasını isteyen sabit bir bildirim gelir. Bildirim soru metnini içermez. Bob, modelin soruyu okuması için `yes`, reddetmek için `no` yazar.
3. Bob göndermeden önce yanıtın tamamını inceler. Taslağı reddedip bir düzeltme isteyebilir. Alice yanıtı soruyu gönderdiği projede inceler.

Bir kişiye `@bob`, belirli bir projeye `@bob/api` adresiyle ulaşabilirsin. Kişiye gönderilen soru tek bir oturuma gelir. Bob inceleme sırasında `route PROJECT` yazarak soruyu başka bir yerel oturuma yönlendirebilir. Hedef çevrimdışıysa mesaj süresi dolana kadar bekler.

## CLI

![LANA2A alfa sürümünde lana2a version ve lana2a help komutlarının gerçek terminal çıktısı](docs/readme/cli.png)

| Komut | İşlev |
| --- | --- |
| `lana2a status` | Parmak izini, profil dizinini, kişileri ve kuyruk kayıtlarının özetini gösterir. |
| `lana2a interface NAME` | Bağdaştırıcıyı değiştirir. Ardından istemcileri yeniden başlat. |
| `lana2a ttl 48h` | Yeni soruların ve yanıtlarının geçerlilik süresini ayarlar. Varsayılan 24 saattir. 1 dakika ile 720 saat arasında seçim yapabilirsin. |
| `lana2a policy bob api manual` | Yerel `api` projesinde Bob’dan gelen içerikleri ve Bob’a giden yanıtları incelemeye açar. Varsayılan ayardır. |

<details>
<summary><strong>Onay istisnaları ve dosya ekleri</strong></summary>

`manual` yerine `auto-read` seçersen model gelen metni onaysız okur. `auto-reply`, kabul edilen sorulara verilen metin yanıtlarını ek onay almadan gönderir. `auto` her iki istisnayı etkinleştirir. Proje adı olarak tırnak içinde `"*"` kullanırsan ayar o kişinin tüm yerel projelerinle iletişiminde geçerli olur. Projeye özel bir kural varsa öncelik onundur. İstisna tanımlamadan önce agent’ın araçlara ve hassas verilere erişimini değerlendir.

İlk sorunun gönderimi, eşleştirme ve dosya aktarımı her zaman insan onayı gerektirir. `peers`, `ask`, `inbox` ve `reply` MCP araçlarında onay verme parametresi yoktur. Metin veya kod UTF-8 biçiminde en fazla 4.096 bayt olabilir.

En fazla 1 MiB büyüklüğünde normal bir dosyayı profilindeki `Share` klasörüne yerleştir ve yalnızca dosya adını belirt. Onay formunda ad, boyut ve SHA-256 özeti görünür. Gelen dosyalar `Received` klasörüne benzersiz bir ön ek ve `.download` uzantısıyla kaydedilir. Açmadan önce dosyaları incele. İki klasör de şifreli kasanın dışındadır.

</details>

## Ağ üzerinden hangi veriler geçer?

LANA2A, yerel ağda agent’lar arası iletişim anlamına gelen “Local Area Network Agent-to-Agent” ifadesinin kısaltmasıdır.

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
    L <-->|"LAN üzerinden karşılıklı TLS 1.3"| R
```

LANA2A, eşleştirme sırasında Ed25519 anahtarlarının parmak izlerini sabitler. Aynı kullanıcının CLI oturumları, anahtarı sistem anahtarlığında tutulan AES-GCM kasasını kilitleyerek paylaşır. Eşleştirme uzaktan terminal erişimi sağlamaz. Gelen içerikleri dikkatle incele ve agent’ları kısıtlı yetkilerle çalıştır.

<details>
<summary><strong>Keşif, güvenlik duvarı ve teslimat sınırları</strong></summary>

- Seçilen bağdaştırıcı her üç saniyede bir `239.255.76.65:48620/UDP` adresine imzalı bir duyuru gönderir. Kimlik, kullanıcı adı, proje etiketi, IP ve port ağda görünür. Oturum etiketleri `api-2` gibi ekler alabilir. Bu etiketler yönlendirme içindir ve aynı kullanıcı kimliğini paylaşır.
- Uygulama için multicast trafiğine ve gelen TCP bağlantılarına **yalnızca güvenilen alt ağda** izin ver. Her oturumun TCP portunu işletim sistemi belirler. VPN, VLAN ve istemci izolasyonu keşfi engelleyebilir. Özel IP adresi tek başına cihazın fiziksel olarak aynı ağda olduğunu kanıtlamaz.
- Süre dolmadan iki tarafın aynı anda çevrimiçi olması gerekir. Herhangi bir yerel oturum giden mesajları yeniden göndermeyi deneyebilir. İnceleme ve yanıt işlemleri ilgili projede gerçekleşir. Kasa en fazla 1.024 kayıt ve 32 MiB serileştirilmiş veri tutar. Tamamlanan kayıtların tekrar teslimatı önleyen bilgileri süre sonuna kadar korunur. Uygulama, kasaya eriştiğinde süresi dolan kayıtları temizler. Sistem saatlerini eşitle.
- Aynı işletim sistemi yetkilerine sahip süreçler anahtarlığa erişebilir veya kuralları değiştirebilir. Model çağrılarını, geçmişi, araç günlüklerini ve otomatik onayları istemciler yönetir. Bildirim bile token harcayabilir. LANA2A henüz bağımsız güvenlik denetiminden geçmedi.

</details>

## Doğrulama ve katkı

```sh
make check test race
docker compose run --rm --build test
docker compose run --rm --build cli version
```

Compose, yalıtılmış bir ağda keşfi, TLS bağlantısını, iki MCP istemcisini, onay ve yanıt akışını test eder. CLI imajı çevrimdışı bir çalışma testi sunar. Masaüstü entegrasyonu, yerel soketlere ve anahtarlığa erişebilmek için doğrudan işletim sisteminde çalışır.

Bu alfa sürümü birebir mesajlaşmayı destekler. Grup sohbeti ve A2A protokolüyle uyumluluk bu sürümün kapsamı dışındadır.

[Katkı ve sürümler](CONTRIBUTING.md) · [Değişiklikler](CHANGELOG.md) · [SonarQube Cloud](https://sonarcloud.io/project/overview?id=atakankizilyuce_lana2a) · [Analiz kurulumu](docs/sonarcloud.md) · [Güvenlik açığı bildirimi](SECURITY.md)

[Apache License 2.0](LICENSE) · [NOTICE](NOTICE) · İlk geliştirici Atakan Kızılyüce. Ürününüzde geliştirici adına yer vermeniz memnuniyetle karşılanır.
