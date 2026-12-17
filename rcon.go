package main

import (
	"bufio"
	"regexp"
	"strings"

	"github.com/gorcon/rcon"
	"github.com/pkg/errors"
)

type (
	Player struct {
		Name string `json:"name"`
		Uuid string `json:"uuid"`
	}
	PlayerList struct {
		Server  string            `json:"server"`
		Players map[string]Player `json:"players"`
	}
)

// a little regex helper
// https://stackoverflow.com/a/53587770
func findNamedMatches(regex *regexp.Regexp, str string) map[string]string {
	match := regex.FindStringSubmatch(str)

	results := map[string]string{}
	for i, name := range match {
		results[regex.SubexpNames()[i]] = name
	}
	return results
}

// check if rcon server is up
func (s *Server) isRconUp() bool {
	conn, err := rcon.Dial(s.RconUrl+":"+s.RconPort, s.RconPass)
	if err != nil {
		return false
	}
	defer conn.Close()
	return true
}

// send an rcon command from here
func (s *Server) sendRcon(command string) (string, error) {
	conn, err := rcon.Dial(s.RconUrl+":"+s.RconPort, s.RconPass)
	if err != nil {
		return "", errors.WithMessage(err, "connecting to RCON failed")
	}
	defer conn.Close()

	response, err := conn.Execute(command)
	if err != nil {
		return "", errors.WithMessage(err, "executing RCON failed")
	}

	return response, nil
}

// get players for a server
func (s *Server) listPlayers() (map[string]Player, error) {
	players := make(map[string]Player)

	response, err := s.sendRcon("ListPlayers")
	if err != nil {
		return players, errors.WithMessage(err, "error sending ListPlayers to rcon")
	}

	scanner := bufio.NewScanner(strings.NewReader(response))
	pattern := `^(?P<num>\d+). (?P<name>.+), (?P<uuid>.+)$`
	re := regexp.MustCompile(pattern)

	for scanner.Scan() {
		line := scanner.Text()
		match := findNamedMatches(re, line)

		if match != nil && match["num"] != "" {
			players[match["num"]] = Player{Name: match["name"], Uuid: match["uuid"]}
		}
	}

	return players, nil
}
