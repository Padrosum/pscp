# pscp

`pscp`, yalnızca klasik SCP Wiki makalelerini Türkçeye çevirmek için geliştirilmiş,
minimal bir Go CLI uygulamasıdır. Kaynak HTML'yi indirir, `#page-content` DOM
alanını temizler, Markdown'a dönüştürür, metinsel parçaları OpenRouter üzerinden
çevirir ve belgeyi yerel bir Markdown dosyası olarak üretir. Web arayüzü,
veritabanı, daemon veya genel amaçlı sağlayıcı soyutlaması içermez.

> Çıktılar makine çevirisidir ve yayımlanmadan önce insan denetiminden
> geçirilmelidir.

## Özellikler

- `173`, `SCP-173`, `scp-173` ve kanonik SCP Wiki URL girdileri
- DOM tabanlı ana içerik çıkarma; rating, navigasyon ve JavaScript artıklarını temizleme
- Başlık, paragraf, liste, alıntı, tablo, kod, bağlantı ve uzak görsel desteği
- URL, kod ve SCP gösterimlerini LLM'den bağımsız koruma
- Kimliklendirilmiş, katı biçimde doğrulanan JSON çeviri yanıtları
- Her istekte yerleşik SCP terminoloji sözlüğü
- 429/5xx/ağ/geçersiz JSON durumlarında sınırlı exponential backoff
- Atomik dosya cache'i, yarıda kalan çeviriye devam ve kaynak hash kontrolü
- SIGINT/SIGTERM ile güvenli iptal
- Tek, statik olarak dağıtılabilir Go binary'si

## Gereksinimler

- Go 1.23 veya daha yeni bir sürüm
- Bir OpenRouter API anahtarı
- SCP Wiki ve OpenRouter'a HTTPS erişimi

Test takımı gerçek OpenRouter anahtarı veya internet erişimi gerektirmez.

## Kurulum ve kaynaktan derleme

```bash
git clone <repository-url>
cd pscp
go build -o pscp ./cmd/pscp
```

İsteğe bağlı sürüm bilgisi:

```bash
go build -ldflags '-X main.version=0.1.0' -o pscp ./cmd/pscp
```

## API anahtarı

İlk çalıştırmada `OPENROUTER_API_KEY` ayarlı değilse uygulama anahtarı terminalde
gizli olarak sorar ve kullanıcı yapılandırma dizinindeki
`pscp/credentials.json` dosyasına `0600` izinle kaydeder. Sonraki çalıştırmalarda
bu kayıt otomatik kullanılır. Ortam değişkeni varsa kayıtlı anahtardan önceliklidir:

```bash
export OPENROUTER_API_KEY="..."
```

Linux'ta varsayılan kayıt yolu genellikle
`~/.config/pscp/credentials.json` olur. Anahtar TOML, cache veya loglara yazılmaz.
Etkileşimli terminal bulunmayan CI ortamlarında ortam değişkeni zorunludur.

OpenRouter proje başlıkları isteğe bağlıdır:

```bash
export OPENROUTER_HTTP_REFERER="https://example.org"
export OPENROUTER_APP_NAME="pscp"
```

## Yapılandırma

Program varsayılan olarak varsa `./config.toml` dosyasını okur. Başka bir dosya
`--config PATH` ile seçilebilir. Başlangıç için `config.example.toml` dosyasını
kopyalayın:

```bash
cp config.example.toml config.toml
```

API anahtarını TOML dosyasına koymayın. Varsayılan model
`deepseek/deepseek-v4-flash` modelidir. OpenRouter, hesabın gizlilik politikasıyla
uyumlu kullanılabilir sağlayıcıyı seçebilir ve gerektiğinde provider fallback
uygulayabilir. İlk sürüm güvenilir seri işlem için yalnızca `concurrency = 1`
kabul eder. CLI'daki `--model`, `--output-dir`,
`--cache-dir` ve `--chunk-max-chars` değerleri TOML ayarlarını geçersiz kılar.

## Kullanım

```bash
./pscp scp-173
./pscp 173
./pscp https://scp-wiki.wikidot.com/scp-173
./pscp translate scp-173
./pscp --model deepseek/deepseek-v4-flash scp-049
./pscp --force https://scp-wiki.wikidot.com/scp-682
./pscp --config config.toml scp-096
```

Tüm seçenekler:

```text
--config PATH
--model MODEL
--output-dir PATH
--cache-dir PATH
--chunk-max-chars N
--force
--no-cache
--verbose
--version
```

Varsayılan çıktı `translations/scp-173.md` olur. Başarı durumunda dosyanın yolu
yazdırılır; her chunk için kısa bir ilerleme satırı gösterilir.

## Cache ve devam ettirme

`.cache/<slug>/` altında temiz kaynak, belge modeli, istek/yanıt JSON'ları ve
`state.json` tutulur. Her başarılı chunk atomik olarak hemen yazılır. İşlem
kesilirse sonraki çalıştırma tamamlanmış uyumlu chunk'ları yeniden API'ye
göndermez. Kaynak hash'i, model, hedef dil veya yerleşik sözlük değiştiğinde eski
çeviri yanıtları kullanılmaz. Tamamlanmış ve güncel çıktı gereksiz API çağrısı
yapmadan bildirilir.

`--force` tüm chunk'ları yeniden çevirir. `--no-cache` cache okuma/yazmayı kapatır;
bu durumda kesilen işlem devam ettirilemez. Başarılı cache otomatik silinmez.

## Çıktı biçimi

Belge ve YAML front matter tamamen uygulama tarafından oluşturulur. Kaynak URL,
normalize edilmiş kaynak hash'i, erişim zamanı, model, dil, makine çevirisi
durumu ve `CC BY-SA 3.0` lisans bilgisi eklenir. LLM dosya adı, URL, metadata,
Markdown sırası veya bütün belgeyi üretmez.

Bağlantılar özgün hedefleriyle korunur. Göreli hedefler kaynak sayfaya göre mutlak
hale getirilir. Görseller indirilmez; güvenli uzak HTTPS URL'leri Markdown içinde
kalır. `javascript:` ve data URI hedefleri reddedilir.

## Desteklenen sayfalar ve sınırlamalar

İlk sürüm yalnızca `https://scp-wiki.wikidot.com/scp-NNN` biçimindeki klasik SCP
makalelerini destekler. Tale, hub, kullanıcı tarafından belirtilen başka hostlar
ve genel wiki sayfaları bilinçli olarak reddedilir. Ağır JavaScript ile render
edilen deneysel sayfalar, özel CSS görselleri ve karmaşık interaktif bileşenler
eksiksiz dönüştürülmeyebilir. Asset indirme ve yalnızca değişen blokları çevirme
bu sürümün kapsamında değildir.

## Güvenlik

Kullanıcı URL'leri HTTPS şeması, sabit host ve SCP slug biçimiyle doğrulanır;
redirect'ler SCP Wiki dışına çıkamaz ve yanıt boyutu 10 MiB ile sınırlıdır. HTML
çalıştırılmaz. Çıktı/cache yolları doğrulanmış slug'dan türetilir, atomik geçici
dosya+rename ile yazılır ve mevcut symlink hedefleri reddedilir. API anahtarı
yalnızca izinleri `0600` olan özel credential dosyasına yazılır; TOML, cache,
çeviri çıktısı, hata mesajı veya verbose loga eklenmez.

## Testler

```bash
go test ./...
go vet ./...
```

Testler sentetik kısa SCP fixture'ları, fake translator ve `httptest.Server`
üzerindeki sahte OpenRouter yanıtlarını kullanır. Gerçek API çağrısı yapılmaz.

## Lisans ve SCP içeriği

Uygulama kodu [GNU General Public License v3.0](LICENSE) altındadır.

SCP Foundation ve SCP Wiki içeriği uygulama kodundan ayrıdır ve ilgili sitenin
Creative Commons Attribution-ShareAlike 3.0 (`CC BY-SA 3.0`) koşullarına tabidir.
Üretilen veya yayımlanan çeviriler kaynak sayfaya atfı ve geçerli lisans
bildirimini korumalıdır. Kullanıcı, çeviriyi paylaşırken kaynak yazarlarının ve
SCP Wiki'nin gerekli atıflarını sağlamaktan sorumludur.
