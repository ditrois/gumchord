> Arsip/preview alur lama, bukan task baru. Creator aktif sudah berpindah ke alur Prema → review Jyo di `docs/chord-workflow.md`. Kebijakan terbit saat ini adalah target acak 10–30/hari WITA dengan prioritas views tertinggi dan pembagian 50/50 jika stok kedua kelompok cukup. Slot tersisa diisi dari kelompok lain; angka 50 di arsip berikut tidak berlaku sebagai batas publikasi baru.

Target **{{DATE}} (WITA): siapkan hingga {{MAX_SONGS}} lagu baru untuk Ready to Publish setelah lolos pemeriksaan kualitas** di [GumChord](https://gumchord.com), ditugaskan kepada @nyomanjyotisa.

**{{MAX_SONGS}} adalah batas atas, bukan kuota wajib.** Jika hanya 12 lagu lolos review, tandai 12 sebagai Ready to Publish; lagu yang belum siap tetap sebagai draft. Jangan menurunkan standar atau menambah teks generik untuk mengejar jumlah.

Saat issue dibuat, sitemap memuat **{{PUBLISHED_COUNT}} lagu terbit**. Angka ini hanya baseline; setiap lagu yang diklaim terbit harus memiliki URL baru yang berbeda dan sudah diverifikasi.

## Mulai di Studio

1. Buka [Studio lagu](https://gumchord.com/admin/songs) dan [Studio artis](https://gumchord.com/admin/artists).
2. Pilih hingga {{MAX_SONGS}} lagu baru; prioritaskan lagu Bali yang relevan. Periksa [katalog terbit](https://gumchord.com/chord), draft di Studio, serta issue batch sebelumnya agar pekerjaan dan halaman tidak duplikat. Jangan menerbitkan ulang lagu lama sebagai lagu baru.
3. Ikuti [aturan editorial GumChord](https://github.com/ditrois/gumchord-private/blob/main/EDITORIAL_RULES.md). Mulai sebagai draft, lakukan review, lalu pilih Ready to Publish. Status ini tetap privat sebelum jadwal aktif atau tindakan manual menerbitkannya.
4. **Persetujuan jadwal otomatis 8 Desember 2026 berlaku untuk lagu Ready yang telah selesai direview:** maksimal 50 per hari WITA, dipilih acak oleh server. Jangan memublikasikan batch secara manual dari issue ini. Di luar jadwal tersebut tetap diperlukan persetujuan eksplisit pengguna untuk daftar/batch. Lihat [jadwal dan tombol jeda](https://gumchord.com/admin/publications).

## Standar setiap lagu

- Pastikan judul, artis, versi lagu, kredit dan status penggunaan materi sesuai sumber yang dapat diperiksa.
- Saat membuat/mengedit profil artis, ikuti bagian **Metadata profil artis** pada aturan editorial. Pertahankan ringkasan kurasi; ringkasan kosong memakai fallback dari judul terbit secara otomatis. Jangan menyalin fallback ke kolom ringkasan atau memasukkan judul draft/Ready ke metadata publik.
- Ikuti **Referensi artis yang bisa dibuka**: satu sumber per paragraf, deskripsi karya/klaim dan versi diikuti satu URL HTTP(S) lengkap pada baris berikutnya; format `Kanal: https://www.youtube.com/@artis` juga didukung. Tanpa HTML/Markdown. Bedakan kanal, video, katalog, kumpulan tautan dan website; periksa label, tujuan lengkap dan akses keyboard pada pratinjau. Jangan mengarang kutipan, kepakaran, izin atau review rekaman.
- Penuhi minimum tiap kolom sebelum Ready. **Ringkasan lagu** 50, **Cerita di balik lagu** 400, **Catatan bermain** 600, **Kredit lagu** 20, dan **Catatan sumber / izin** 20 karakter. Tulis konteks dan panduan yang khusus untuk lagu tersebut. Catat fakta yang terverifikasi dan batas informasi yang tersedia. Jangan menambah teks sekadar mengejar panjang halaman atau menjanjikan indeks Google.
- Pertahankan kata yang dinyanyikan; jangan memparafrase lirik demi keunikan. Susun chord dan label Intro, Bait, Reff, Interlude, Bridge atau Outro sesuai bagian yang memang ada. Rapikan titik dekoratif dan periksa posisi masuk chord.
- Periksa nada, slash chord, pengulangan, preview, transpose dan autoscroll. Jangan mengarang nama peninjau atau mengklaim review musikal yang belum dilakukan.
- Ikuti **Dasar kunci bagan, capo dan nada rekaman**: `musical_key` adalah bentuk akor bagan awal, bukan nada rekaman terverifikasi. Bedakan bentuk, nada bunyi dengan capo pada stem standar, dan bukti pemeriksaan versi rekaman. Contoh C + capo 5 berbunyi F; Tombol −/+ dapat mengembalikan kunci bagan awal. Biarkan nada rekaman yang belum diperiksa tetap tidak diketahui, pertahankan bukti/ketidakpastian pada catatan bermain, dan periksa bahwa label serta metadata publik tidak mengubah artinya.
- **Cerita di balik lagu:** kembangkan sudut yang khusus untuk lagu ini (konflik, perubahan bait/reff, humor, gambaran atau konteks versi yang bersumber). Metadata rilis saja tidak cukup; bedakan pembacaan editorial dari maksud pencipta dan kehidupan artis.
- **Catatan bermain:** jelaskan langkah latihan, lokasi pada bagan, alasan pemilihan bentuk/voicing dan cara mengecek hasil. Sertakan sedikitnya tiga temuan/latihan spesifik; variasikan struktur sesuai kebutuhan lagu. Pola strumming, hitungan dan dinamika usulan harus diberi label sebagai saran latihan, tanpa mengarang tempo/durasi rekaman.
- **Kredit lagu:** periksa sumber primer per lagu untuk vokal, pencipta/penulis lirik, aransemen, produser/label dan versi yang tersedia. Tautkan sumber peran; pisahkan dari penataan GumChord. Jangan menebak nama atau memanjangkan kredit dengan teks pengisi.
- **Review silang dalam batch:** bandingkan pembukaan, pokok bahasan, contoh dan penutup. Jika paragraf tetap cocok untuk lagu lain hanya dengan mengganti judul/artis/akor, tulis ulang atau hapus. Panjang mengikuti informasi yang bermanfaat; tidak ada jumlah kata minimum atau janji indeks Google.
- Ikuti **Tanggal perubahan konten dan lastmod**: tanggal rilis, unggah video, impor arsip, views dan review musikal berbeda dari perubahan isi halaman. Jangan menyegarkan lagu yang tidak berubah untuk meniru kebaruan Google/AI. Simpan ulang/impor identik tidak memperbarui `lastmod`; riwayat tidak diketahui tetap tanpa tanggal. Gunakan alur aplikasi dan jangan memaksa tanggal baru agar pemeriksaan lolos.
- Catat bukti review setiap lagu: sudut cerita, tiga temuan/latihan spesifik, sumber kredit, hal yang belum diketahui dan hasil review silang. Isi ringkasan, cerita, catatan bermain, kredit serta referensi yang sesuai. Rincian arsip/provenance internal tidak boleh muncul di halaman publik.
- Setelah pemeriksaan selesai, simpan sebagai Ready to Publish dan periksa lewat Studio. Sebelum waktu terbitnya, pastikan belum muncul pada katalog publik, API, atau [sitemap](https://gumchord.com/sitemap.xml). Setelah dipilih jadwal otomatis yang disetujui pengguna dan benar-benar terbit, verifikasi URL publik. Jangan menandai Ready pada bagan tanpa lirik atau review yang belum selesai.
- Setelah cache publik sempat kedaluwarsa (minimal enam menit dari publikasi), ikuti **Read-only publication verification** di `docs/seo-geo-rules.md`: simpan manifest batch privat di `storage/seo/`, periksa URL baru, satu Draft, satu Ready dan satu placeholder dengan checker GET-only. Bedakan lolos HTTP/kanonis/sitemap dari benar-benar terindeks Google; catat pemeriksaan Search Console bertanggal secara terpisah. Jangan kirim indexing otomatis, mengubah status lagu untuk membuat pemeriksaan lolos, atau menyalin URL privat dan data traffic/query pemilik ke Git/komentar issue.

## Slot opsional — maksimal {{MAX_SONGS}} lagu baru

Ganti baris yang dipakai dengan **judul — artis — URL Studio — status — referensi — bukti review cerita/catatan/kredit**. Centang setelah review dan status Ready to Publish diverifikasi. Hapus slot yang tidak dipakai saat menutup batch; slot kosong bukan kewajiban menerbitkan lagu tambahan. Catat lagu yang belum lolos sebagai draft atau pekerjaan tertunda, bukan sebagai hasil terbit.

{{SONG_CHECKLIST}}

## Laporan selesai

Komentari issue dengan jumlah lagu yang direview, Ready to Publish, terbit melalui jadwal yang disetujui, dan ditunda; tautan Studio untuk daftar Ready yang menunggu jadwal; URL baru yang benar-benar terbit; jumlah katalog sebelum/sesudah; ringkasan review cerita/catatan/kredit dan hasil review silang; serta hambatan yang masih ada. Jika hasilnya nol, catat alasan tanpa memaksakan publikasi. Menunggu jadwal atau persetujuan publikasi di luar alur otomatis adalah hasil yang sah; jangan menerbitkan lagu demi menutup issue.

Periksa beberapa halaman di Search Console bila akses tersedia; catat batas kuota apa adanya. Tinjau status batch mingguan dan selidiki pertumbuhan halaman duplikat atau tidak terindeks. Pengiriman indeks tidak sama dengan sudah terindeks, dan keterlambatan indeks saja bukan bukti penalti Google.

Tutup issue setelah review batch selesai, seluruh hasil terbit yang dilaporkan sudah diverifikasi, dan alasan jumlah di bawah {{MAX_SONGS}} beserta draft/pekerjaan tertunda sudah dicatat. Tidak wajib mencapai {{MAX_SONGS}} untuk menutup issue. Jika review batch atau laporannya belum selesai, biarkan terbuka dan catat progres. Issue baru tetap dibuat setiap hari; cek backlog sebelum memilih lagu berikutnya.

Issue harian ini dibuat otomatis. Menjalankan ulang generator pada tanggal WITA yang sama tidak membuat issue kedua, termasuk jika issue pertama sudah ditutup. Generator hanya membuat tugas; generator tidak mengubah atau memublikasikan konten website secara otomatis.
