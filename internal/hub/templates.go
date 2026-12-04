package hub

import (
	"github.com/go-chi/chi/v5"
	"github.com/nodahub/nodahub/internal/model"
	"github.com/nodahub/nodahub/internal/sub"
	"net/http"
	"strconv"
)

func (s *Server) templateRoutes(a chi.Router) {
	a.Get("/api/templates", func(w http.ResponseWriter, r *http.Request) { v, e := s.store.ListTemplates(); result(w, v, e) })
	a.Post("/api/templates", s.template)
	a.Put("/api/templates/{id}", s.template)
	a.Delete("/api/templates/{id}", s.template)
}
func (s *Server) template(w http.ResponseWriter, r *http.Request) {
	var t model.SubTemplate
	var e error
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if r.Method == "DELETE" {
		result(w, ok, s.store.DeleteTemplate(id))
		return
	}
	code := 201
	if r.Method == "PUT" {
		t, e = s.store.GetTemplate(id)
		if e != nil {
			result(w, nil, e)
			return
		}
		code = 200
	}
	created := t.CreatedAt
	if !body(w, r, &t) {
		return
	}
	t.ID = id
	t.CreatedAt = created
	if err := sub.ValidateTemplate(t.Format, t.Content); err != nil {
		fail(w, 400, err.Error())
		return
	}
	t, e = s.store.SaveTemplate(t)
	if e != nil {
		result(w, nil, e)
		return
	}
	reply(w, code, t)
}
