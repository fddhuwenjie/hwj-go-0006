package quota

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Server struct{ service *Service }

func NewServer(service *Service) *Server { return &Server{service: service} }
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 3 && parts[0] == "v1" && parts[1] == "accounts" && r.Method == http.MethodPut {
		var in struct {
			Limit int64 `json:"limit"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "invalid json", 400)
			return
		}
		value, err := s.service.SetLimit(parts[2], in.Limit)
		respond(w, value, err)
		return
	}
	if len(parts) == 4 && parts[0] == "v1" && parts[1] == "accounts" && parts[3] == "reservations" && r.Method == http.MethodPost {
		var in struct {
			Key        string `json:"key"`
			Amount     int64  `json:"amount"`
			TTLSeconds int64  `json:"ttl_seconds"`
		}
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "invalid json", 400)
			return
		}
		value, err := s.service.Reserve(ReserveRequest{AccountID: parts[2], IdempotencyKey: in.Key, Amount: in.Amount, TTL: time.Duration(in.TTLSeconds) * time.Second}, time.Now().UTC())
		respond(w, value, err)
		return
	}
	if len(parts) == 3 && parts[0] == "v1" && parts[1] == "accounts" && r.Method == http.MethodGet {
		value, err := s.service.Account(parts[2])
		respond(w, value, err)
		return
	}
	if strings.Trim(r.URL.Path, "/") == "v1/audit" && r.Method == http.MethodGet {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		respond(w, s.service.Audit(r.URL.Query().Get("account_id"), r.URL.Query().Get("action"), limit), nil)
		return
	}
	http.Error(w, "not found", http.StatusNotFound)
}
func respond(w http.ResponseWriter, value any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(value)
}
