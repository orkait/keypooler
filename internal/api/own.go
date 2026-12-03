package api

import "net/http"

func (s *Server) ListOwnKeys(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.resolveDrawCaller(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, s.listedKeys(func(tierID string) bool { return caller.allowedTierIDs[tierID] }))
}

func (s *Server) AddOwnKey(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.resolveDrawCaller(w, r)
	if !ok {
		return
	}
	k, ok := decodeAddKey(w, r)
	if !ok {
		return
	}
	tier, ok := s.tierNamed(r.Context(), w, k.body.Tier)
	if !ok {
		return
	}
	if !caller.allowedTierIDs[tier.ID] {
		writeError(w, http.StatusForbidden, msgTierOutside+k.body.Tier)
		return
	}
	s.storeKey(w, r, k, tier)
}

func (s *Server) DeleteOwnKey(w http.ResponseWriter, r *http.Request) {
	caller, ok := s.resolveDrawCaller(w, r)
	if !ok {
		return
	}
	if !s.keyInScope(w, caller, r.PathValue(pathID)) {
		return
	}
	s.DeleteKey(w, r)
}
