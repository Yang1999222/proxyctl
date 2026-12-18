package api

func (s *Server) MountUI() {
	ui := UIStatic()
	if s.serveAuth != nil {
		ui = s.serveAuth.withBootstrapCookie(ui)
	}
	s.mux.Handle("/", ui)
}