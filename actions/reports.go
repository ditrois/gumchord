package actions

import (
	"app/models"
	"context"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"net/url"
	"strings"
)

type ReportInput struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	PageURL  string `json:"page_url"`
	Message  string `json:"message"`
	Website  string `json:"website"`
}

func (f *ReportInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Category, rule.Required.Message("Pilih jenis pesan."), rule.In("correction", "copyright", "general", "request").Message("Jenis pesan tidak valid.")),
		rule.Field(&f.Name, rule.Required.Message("Isi namamu."), rule.Max(120).Message("Nama maksimal 120 karakter.")),
		rule.Field(&f.Email, rule.Required.Message("Isi alamat email."), rule.Email.Message("Masukkan alamat email yang valid."), rule.Max(254).Message("Email terlalu panjang.")),
		rule.Field(&f.PageURL, rule.Max(2048).Message("Alamat halaman terlalu panjang."), rule.Func(func(ctx context.Context, field validation.Field) error {
			raw := field.String()
			if raw == "" {
				return nil
			}
			u, err := url.Parse(raw)
			base, baseErr := url.Parse(config.From(ctx).App.URL)
			if err != nil || baseErr != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || !strings.EqualFold(u.Host, base.Host) || strings.ContainsAny(raw, "\r\n\t") {
				return field.Fail("Gunakan alamat halaman GumChord yang valid.")
			}
			return nil
		})),
		rule.Field(&f.Message, rule.Required.Message("Isi pesanmu."), rule.Min(20).Message("Jelaskan laporan dalam minimal 20 karakter."), rule.Max(6000).Message("Pesan maksimal 6.000 karakter.")),
		rule.Field(&f.Website, rule.Max(200)),
	)
}

func SubmitReport(ctx context.Context, f ReportInput) error {
	if err := validateChanges(ctx, &f); err != nil {
		return err
	}
	if f.Website != "" {
		return nil
	}
	now := date.Now(ctx).UTC().Format("2006-01-02 15:04:05")
	_, err := db.Exec(ctx, "insert into reports (category,name,email,page_url,message,status,revision,created_at,updated_at) values (?,?,?,?,?,'new',1,?,?)", f.Category, f.Name, f.Email, f.PageURL, f.Message, now, now)
	return err
}

type ReportStatus struct {
	Status   string `json:"status"`
	Revision int    `json:"revision"`
}

func (f *ReportStatus) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.Required, rule.In("new", "resolved", "spam")),
		rule.Field(&f.Revision, rule.Required, rule.Min(1)),
	)
}
func UpdateReport(ctx context.Context, id int64, f ReportStatus) error {
	if err := auth.Authorize(ctx, models.ManageCatalogue()); err != nil {
		return err
	}
	if err := validateChanges(ctx, &f); err != nil {
		return err
	}
	result, err := db.Exec(ctx, "update reports set status=?, revision=revision+1, updated_at=? where id=? and revision=?", f.Status, date.Now(ctx).UTC().Format("2006-01-02 15:04:05"), id, f.Revision)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEditConflict
	}
	return nil
}
