package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"net/http"
)

// https://www.alexedwards.net/blog/basic-authentication-in-go
func (c *Config) basicAuth(next http.HandlerFunc) http.HandlerFunc {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, ok := r.BasicAuth()
		if ok {
			usernameHash := sha256.Sum256([]byte(username))
			passwordHash := sha256.Sum256([]byte(password))
			expectedUsernameHash := sha256.Sum256([]byte(c.Auth.Username))
			expectedPasswordHash := sha256.Sum256([]byte(c.Auth.Password))

			usernameMatch := (subtle.ConstantTimeCompare(usernameHash[:], expectedUsernameHash[:]) == 1)
			passwordMatch := (subtle.ConstantTimeCompare(passwordHash[:], expectedPasswordHash[:]) == 1)

			if usernameMatch && passwordMatch {
				next.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("WWW-Authenticate", `Basic realm="restricted", charset="UTF-8"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
	})
}

func (c *Config) listPlayers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	playerLists := make(map[string]PlayerList)

	for _, server := range c.Servers {
		// check if server is up with docker client
		is_up := server.isRconUp()
		// if so, get the server info
		if is_up {
			players, err := server.listPlayers()
			if err != nil {
				http.Error(w, "error sending ListPlayers to rcon", http.StatusInternalServerError)
				return
			}
			playerLists[server.Uuid] = PlayerList{Server: server.Uuid, Players: players}
		}
	}

	if err := json.NewEncoder(w).Encode(playerLists); err != nil {
		http.Error(w, "failed to encode json response", http.StatusInternalServerError)
		return
	}
}
