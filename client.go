package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/pkg/errors"
)

type (
	APIClient struct {
		baseUrl string
		apiKey  string
		c       *http.Client
	}

	Response struct {
		Error error
		Body  []byte
	}

	ErrorResponse struct {
		StatusCode int    `json:"statusCode"`
		ErrorCode  string `json:"errorCode"`
		Message    string `json:"message"`
	}

	ListResponse struct {
		Object string `json:"object"`
		Data   []File `json:"data"`
	}

	File struct {
		Object     string `json:"object"`
		Attributes struct {
			Name        string `json:"name"`
			Mimetype    string `json:"mimetype"`
			Size        int    `json:"size"`
			Is_file     bool   `json:"is_file"`
			Created_at  string `json:"created_at"`
			Modified_at string `json:"modified_at"`
		} `json:"attributes"`
	}

	ReadResponse struct {
		content string
	}
)

func (err *ErrorResponse) Error() string {
	if err.ErrorCode == "" {
		return fmt.Sprintf("API error: %s", err.Message)
	}
	return fmt.Sprintf("API error: %s", err.Message)
}

func NewAPIClient(baseUrl string, apiKey string, c *http.Client) *APIClient {
	return &APIClient{
		baseUrl: baseUrl,
		apiKey:  apiKey,
		c:       c,
	}
}

// make an API request
func (c *APIClient) makeRequest(endpoint string, accept_type string, args url.Values, response *Response) error {
	u, err := url.Parse(c.baseUrl)
	if err != nil {
		return errors.WithMessagef(err, "URL parse failed")
	}
	u = u.ResolveReference(&url.URL{Path: endpoint})

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return errors.WithMessagef(err, "make HTTP request failed")
	}
	req.Header.Add("Authorization", "Bearer "+c.apiKey)
	req.Header.Add("Accept", accept_type)
	req.URL.RawQuery = args.Encode()

	res, err := c.c.Do(req)
	if err != nil {
		return errors.WithMessagef(err, "sending request to %s", endpoint)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case 200:
		body, err := io.ReadAll(res.Body)
		if err != nil {
			return errors.WithMessage(err, "reading body response")
		}
		response.Body = body
		return nil
	case 400, 401, 403, 404, 500:
		var errRes any
		body, err := io.ReadAll(res.Body)
		if err != nil {
			return errors.WithMessage(err, "reading body response")
		}
		if err := json.Unmarshal(body, &errRes); err != nil {
			return errors.WithMessage(err, "deserializing error response")
		}
		return errors.New((fmt.Sprint(errRes)))
	default:
		return errors.Errorf("unexpected HTTP response status code: %d", res.StatusCode)
	}
}

// list files at a location in the specified pelican server
func (c *APIClient) ListFiles(uuid string, directory string) (ListResponse, error) {
	args := make(url.Values)

	args.Add("directory", directory)
	var response Response

	if err := c.makeRequest(fmt.Sprintf("/api/client/servers/%s/files/list", uuid), "application/json", args, &response); err != nil {
		return ListResponse{}, errors.WithMessage(err, "failed to make list files request")
	}

	var fileResponse ListResponse
	if err := json.Unmarshal(response.Body, &fileResponse); err != nil {
		return ListResponse{}, errors.WithMessage(err, "failed to deserialize list files response")
	}

	return fileResponse, nil
}

// read a file on the pelican server
func (c *APIClient) ReadFile(uuid string, file string) (ReadResponse, error) {
	args := make(url.Values)

	args.Add("file", file)
	var response Response

	if err := c.makeRequest(fmt.Sprintf("/api/client/servers/%s/files/contents", uuid), "text/plain; charset=utf-8, application/json", args, &response); err != nil {
		return ReadResponse{}, errors.WithMessage(err, "failed to make read files request")
	}

	var fileResponse ReadResponse
	fileResponse.content = string(response.Body)

	return fileResponse, nil
}
