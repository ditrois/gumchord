package publicationretries

import (
	"app/actions"
	"app/handlers/admin"
	"go.laravel.com/web"
)

func Store(r *web.Request) *web.Response {
	id, err := admin.PathID(r, "slot")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[struct {
		Revision int `json:"revision"`
	}]()
	if err != nil || form.Revision < 1 {
		return web.Abort(400)
	}
	if err := actions.RetryPublication(r, id, form.Revision); err != nil {
		return admin.SaveError(err)
	}
	return web.Redirect("/admin/publications").With("status", "Lagu dijadwalkan ulang setelah pemeriksaan Ready; riwayat sebelumnya tetap tersimpan.")
}
