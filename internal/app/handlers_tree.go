package app

import "net/http"

func (a *App) handleTree(w http.ResponseWriter, r *http.Request) {
	sess := sessionFromCtx(r)
	nodes, err := a.tree.Build()
	if err != nil {
		http.Error(w, "failed to read tree", http.StatusInternalServerError)
		return
	}
	nodes = FilterTree(nodes, sess)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(RenderTreeHTML(nodes)))
}
