package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type User struct {
	ID        string    `json:"id"`
	Nickname  string    `json:"nickname"`
	CreatedAt time.Time `json:"createdAt"`
}

type KillEvent struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	DeviceID  string    `json:"deviceId"`
	Count     int       `json:"count"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"createdAt"`
}

type LeaderboardEntry struct {
	Rank       int       `json:"rank"`
	UserID     string    `json:"userId"`
	Nickname   string    `json:"nickname"`
	TotalKills int       `json:"totalKills"`
	LastSeen   time.Time `json:"lastSeen"`
}

type StoreSnapshot struct {
	Users  map[string]User `json:"users"`
	Events []KillEvent     `json:"events"`
}

type Store struct {
	mu     sync.RWMutex
	path   string
	users  map[string]User
	events []KillEvent
}

func NewStore(path string) (*Store, error) {
	store := &Store{
		path:  path,
		users: map[string]User{},
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) load() error {
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()

	var snapshot StoreSnapshot
	if err := json.NewDecoder(file).Decode(&snapshot); err != nil {
		return err
	}
	if snapshot.Users != nil {
		s.users = snapshot.Users
	}
	s.events = snapshot.Events
	return nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(StoreSnapshot{Users: s.users, Events: s.events})
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) CreateUser(nickname string) (User, error) {
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		return User{}, errors.New("nickname is required")
	}
	if len(nickname) > 24 {
		return User{}, errors.New("nickname must be 24 characters or fewer")
	}

	now := time.Now().UTC()
	user := User{
		ID:        newID("user"),
		Nickname:  nickname,
		CreatedAt: now,
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[user.ID] = user
	return user, s.saveLocked()
}

func (s *Store) Users() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()

	users := make([]User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool {
		return users[i].CreatedAt.Before(users[j].CreatedAt)
	})
	return users
}

func (s *Store) AddEvent(input KillEvent) (KillEvent, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return KillEvent{}, errors.New("userId is required")
	}
	if strings.TrimSpace(input.DeviceID) == "" {
		return KillEvent{}, errors.New("deviceId is required")
	}
	if input.Count < 1 || input.Count > 100 {
		return KillEvent{}, errors.New("count must be between 1 and 100")
	}
	if input.Source == "" {
		input.Source = "mock"
	}
	if len(input.Source) > 20 {
		return KillEvent{}, errors.New("source is too long")
	}

	input.ID = newID("evt")
	input.CreatedAt = time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.users[input.UserID]; !ok {
		return KillEvent{}, errors.New("user does not exist")
	}
	s.events = append(s.events, input)
	return input, s.saveLocked()
}

func (s *Store) Leaderboard(limit int) []LeaderboardEntry {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	byUser := map[string]LeaderboardEntry{}
	for _, event := range s.events {
		user := s.users[event.UserID]
		entry := byUser[event.UserID]
		entry.UserID = event.UserID
		entry.Nickname = user.Nickname
		entry.TotalKills += event.Count
		if event.CreatedAt.After(entry.LastSeen) {
			entry.LastSeen = event.CreatedAt
		}
		byUser[event.UserID] = entry
	}

	entries := make([]LeaderboardEntry, 0, len(byUser))
	for _, entry := range byUser {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].TotalKills == entries[j].TotalKills {
			return entries[i].LastSeen.Before(entries[j].LastSeen)
		}
		return entries[i].TotalKills > entries[j].TotalKills
	})
	if len(entries) > limit {
		entries = entries[:limit]
	}
	for i := range entries {
		entries[i].Rank = i + 1
	}
	return entries
}

type Server struct {
	store *Store
}

func main() {
	port := env("PORT", "8080")
	dataPath := env("DATA_PATH", filepath.Join("data", "store.json"))

	store, err := NewStore(dataPath)
	if err != nil {
		log.Fatal(err)
	}
	server := &Server{store: store}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.health)
	mux.HandleFunc("GET /api/v1/users", server.listUsers)
	mux.HandleFunc("POST /api/v1/users", server.createUser)
	mux.HandleFunc("GET /api/v1/leaderboard", server.leaderboard)
	mux.HandleFunc("POST /api/v1/events", server.createEvent)
	mux.HandleFunc("POST /api/v1/simulate", server.simulate)

	handler := withCORS(mux)
	log.Printf("PiLiPaLa API listening on http://127.0.0.1:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, handler))
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listUsers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"users": s.store.Users()})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Nickname string `json:"nickname"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := s.store.CreateUser(req.Nickname)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (s *Server) leaderboard(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	writeJSON(w, http.StatusOK, map[string]any{"leaderboard": s.store.Leaderboard(limit)})
}

func (s *Server) createEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID   string `json:"userId"`
		DeviceID string `json:"deviceId"`
		Count    int    `json:"count"`
		Source   string `json:"source"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	event, err := s.store.AddEvent(KillEvent{
		UserID:   req.UserID,
		DeviceID: req.DeviceID,
		Count:    req.Count,
		Source:   req.Source,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"event":       event,
		"leaderboard": s.store.Leaderboard(20),
	})
}

func (s *Server) simulate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID   string `json:"userId"`
		DeviceID string `json:"deviceId"`
		Min      int    `json:"min"`
		Max      int    `json:"max"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Min <= 0 {
		req.Min = 1
	}
	if req.Max < req.Min {
		req.Max = req.Min
	}
	if req.Max > 10 {
		req.Max = 10
	}
	count := req.Min + rand.Intn(req.Max-req.Min+1)
	event, err := s.store.AddEvent(KillEvent{
		UserID:   req.UserID,
		DeviceID: req.DeviceID,
		Count:    count,
		Source:   "simulator",
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"event":       event,
		"leaderboard": s.store.Leaderboard(20),
	})
}

func readJSON(r *http.Request, out any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(out)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func newID(prefix string) string {
	return fmt.Sprintf("%s_%d_%06d", prefix, time.Now().UnixMilli(), rand.Intn(1000000))
}
