package main

import (
	"bufio"
	"context"
	"encoding/json"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"

	"github.com/moby/moby/client"
	"github.com/pkg/errors"
)

type (
	DockerClient struct {
		Client  *client.Client
		Options client.ContainerLogsOptions
	}

	DockerStatus struct {
		State struct {
			Status     string `json:"Status"`
			Running    bool   `json:"Running"`
			Paused     bool   `json:"Paused"`
			Restarting bool   `json:"Restarting"`
			OOMKilled  bool   `json:"OOMKilled"`
			Dead       bool   `json:"Dead"`
			ExitCode   int32  `json:"ExitCode"`
			Error      string `json:"Error"`
		} `json:"State"`
	}
)

func NewDockerClient(tail_length string) *DockerClient {

	c, err := client.New()
	if err != nil {
		log.Fatal(err)
	}

	return &DockerClient{
		Client: c,
		Options: client.ContainerLogsOptions{
			ShowStdout: true,
			ShowStderr: true,
			Tail:       tail_length,
		},
	}
}

// check if container (server) is up
func (dockerClient *DockerClient) IsUp(container_name string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := dockerClient.Client.ContainerInspect(ctx, container_name, client.ContainerInspectOptions{Size: false})
	if err != nil {
		return false, err
	}
	var status DockerStatus
	err = json.Unmarshal(result.Raw, &status)
	if err != nil {
		return false, err
	}
	return status.State.Running, nil
}

// read logs from container (server) and look for ServerPerf (or whatever other arbitrary substring) log
func (dockerClient *DockerClient) FindLog(container_name string, substring string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	response, err := dockerClient.Client.ContainerLogs(ctx, container_name, dockerClient.Options)
	if err != nil {
		return "", errors.WithMessage(err, "failed to create container logs object")
	}
	defer response.Close()

	line := ""
	scanner := bufio.NewScanner(response)

	// if the line contains ServerPerf, then reassign
	// ultimately this will give us the last relevant line
	for scanner.Scan() {
		if strings.Contains(scanner.Text(), substring) {
			line = scanner.Text()
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if !strings.Contains(line, substring) {
		return "", errors.New("Line containing substring not found in log")
	}
	return line, nil
}
