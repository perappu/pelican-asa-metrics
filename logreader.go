package main

import (
	"bufio"
	"context"
	"log"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"
	"github.com/pkg/errors"
)

type (
	DockerClient struct {
		Client  *client.Client
		Options client.ContainerLogsOptions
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := dockerClient.Client.ContainerInspect(ctx, container_name, client.ContainerInspectOptions{Size: false})
	if err != nil {
		if errdefs.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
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
