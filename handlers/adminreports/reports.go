package adminreports

import (
	"app/actions"
	"app/handlers/admin"
	"app/models"
	"fmt"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"strconv"
)

func Index(r *web.Request) *web.Response {
	status := r.URL.Query().Get("status")
	if status != "" && status != "new" && status != "resolved" && status != "spam" {
		return web.Abort(400)
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 10000 {
			return web.Abort(400)
		}
		page = n
	}
	where := ""
	args := []any{}
	if status != "" {
		where = " where status=?"
		args = append(args, status)
	}
	total, err := db.SelectOne[int](r, "select count(*) from reports"+where, args...)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Select[models.Report](r, "select id,category,name,status,created_at from reports"+where+" order by id desc limit ? offset ?", append(args, 24, (page-1)*24)...)
	if err != nil {
		return web.Fail(err)
	}
	p := admin.Page{Title: "Laporan pengunjung — GumChord", Active: "reports", Reports: rows, Status: status, Total: total}
	admin.PageLinks(&p, "/admin/reports", page)
	return admin.Render("reports", p)
}
func Show(r *web.Request) *web.Response {
	report, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	return admin.Render("report", admin.Page{Title: "Tinjau laporan — GumChord", Active: "reports", Report: report, FormAction: fmt.Sprintf("/admin/reports/%d", report.ID)})
}
func Update(r *web.Request) *web.Response {
	report, err := find(r)
	if err != nil {
		return web.Fail(err)
	}
	f, err := r.Validate[actions.ReportStatus]()
	if err != nil {
		return web.Fail(err)
	}
	if err = actions.UpdateReport(r, report.ID, f); err != nil {
		return admin.SaveError(err)
	}
	return web.Redirect(fmt.Sprintf("/admin/reports/%d", report.ID)).With("status", "Status laporan disimpan.")
}
func find(r *web.Request) (models.Report, error) {
	id, err := admin.PathID(r, "report")
	if err != nil {
		return models.Report{}, err
	}
	return db.SelectOne[models.Report](r, "select * from reports where id=?", id)
}
