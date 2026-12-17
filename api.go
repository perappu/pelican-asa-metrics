package main

import (
	"encoding/json"
	"net/http"
)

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
