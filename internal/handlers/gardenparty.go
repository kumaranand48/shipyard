package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/dotErth/release-orchestrator/internal/auth"
	awsclient "github.com/dotErth/release-orchestrator/internal/aws"
	"github.com/dotErth/release-orchestrator/internal/models"
)

const (
	stemProxyBase = "https://stemproxy.next.erth.ai"
	mappingUUID   = "974d5c4e-7ad8-4730-ba0e-717d0f5fbc9f"
)

// GardenPartyHandler handles GardenParty-related API routes.
type GardenPartyHandler struct {
	httpClient *http.Client
	amplify    *awsclient.AmplifyClient
}

// NewGardenPartyHandler creates a new GardenPartyHandler.
func NewGardenPartyHandler(amplify *awsclient.AmplifyClient) *GardenPartyHandler {
	return &GardenPartyHandler{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		amplify:    amplify,
	}
}

// HandleGetInfo returns the current GardenParty scene configuration.
func (h *GardenPartyHandler) HandleGetInfo(w http.ResponseWriter, r *http.Request) {
	url := fmt.Sprintf("%s/api/mappings/%s", stemProxyBase, mappingUUID)
	resp, err := h.httpClient.Get(url)
	if err != nil {
		writeError(w, http.StatusBadGateway, "failed to reach StemProxy")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		writeError(w, http.StatusBadGateway, fmt.Sprintf("StemProxy returned %d: %s", resp.StatusCode, string(body)))
		return
	}

	var mapping struct {
		GameID  string `json:"game_id"`
		Backend string `json:"backend"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&mapping); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decode StemProxy response")
		return
	}

	info := models.GardenPartyInfo{
		SceneID:  mapping.GameID,
		Backend:  mapping.Backend,
		SceneURL: fmt.Sprintf("https://%s/view.html?sceneID=%s", mapping.Backend, mapping.GameID),
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(info)
}

// HandleUpdate updates the GardenParty scene: StemProxy mapping + Amplify env var + rebuild.
func (h *GardenPartyHandler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	var req models.GardenPartyUpdateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.SceneID == "" {
		writeError(w, http.StatusBadRequest, "scene_id is required")
		return
	}
	if req.Backend != "erth.ai" && req.Backend != "next.erth.ai" {
		writeError(w, http.StatusBadRequest, "backend must be erth.ai or next.erth.ai")
		return
	}

	// Step 1: Update StemProxy mapping
	stemBody := map[string]interface{}{
		"host":           "gardenparty-discord-lts.erth.xyz",
		"path":           "/",
		"backend":        req.Backend,
		"backend_port":   443,
		"discord_app_id": "1389691135601148044",
		"game_id":        req.SceneID,
		"type":           "spa",
	}
	stemJSON, _ := json.Marshal(stemBody)

	stemURL := fmt.Sprintf("%s/api/mappings/%s", stemProxyBase, mappingUUID)
	stemReq, err := http.NewRequest("PUT", stemURL, bytes.NewReader(stemJSON))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to build StemProxy request")
		return
	}
	stemReq.Header.Set("Content-Type", "application/json")

	stemResp, err := h.httpClient.Do(stemReq)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("StemProxy update failed: %v", err))
		return
	}
	defer stemResp.Body.Close()

	if stemResp.StatusCode >= 400 {
		body, _ := io.ReadAll(stemResp.Body)
		writeError(w, http.StatusBadGateway, fmt.Sprintf("StemProxy returned %d: %s", stemResp.StatusCode, string(body)))
		return
	}

	// Step 2: Update Amplify env var
	redirectURL := fmt.Sprintf("https://%s/view.html?sceneID=%s", req.Backend, req.SceneID)
	ctx := r.Context()
	if err := h.amplify.UpdateEnvVar(ctx, "REDIRECT_URL", redirectURL); err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("Amplify env update failed: %v", err))
		return
	}

	// Step 3: Trigger Amplify rebuild
	jobID, err := h.amplify.StartBuild(ctx, "main")
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("Amplify build trigger failed: %v", err))
		return
	}

	userEmail := "unknown"
	if u := auth.GetUser(r); u != nil {
		userEmail = u.Email
	}
	log.Printf("audit: gardenparty update scene_id=%s backend=%s user=%s job_id=%s", req.SceneID, req.Backend, userEmail, jobID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(models.GardenPartyUpdateResponse{
		JobID:   jobID,
		Status:  "PENDING",
		Message: fmt.Sprintf("StemProxy updated, Amplify build %s started", jobID),
	})
}

// HandleGetBuildStatus returns the current Amplify build status.
func (h *GardenPartyHandler) HandleGetBuildStatus(w http.ResponseWriter, r *http.Request) {
	jobID := r.URL.Query().Get("jobId")
	if jobID == "" {
		writeError(w, http.StatusBadRequest, "jobId query parameter is required")
		return
	}

	bs, err := h.amplify.GetBuildStatus(r.Context(), "main", jobID)
	if err != nil {
		writeError(w, http.StatusBadGateway, fmt.Sprintf("failed to get build status: %v", err))
		return
	}

	// Map to model types
	var steps []models.WorkflowJobSummary
	for _, s := range bs.Steps {
		conclusion := ""
		status := "queued"
		switch s.Status {
		case "SUCCEED":
			status = "completed"
			conclusion = "success"
		case "FAILED":
			status = "completed"
			conclusion = "failure"
		case "RUNNING":
			status = "in_progress"
		case "PENDING":
			status = "queued"
		case "CANCELLED", "CANCELLING":
			status = "completed"
			conclusion = "cancelled"
		}
		steps = append(steps, models.WorkflowJobSummary{
			Name:       s.Name,
			Status:     status,
			Conclusion: conclusion,
			DurationS:  s.DurationS,
		})
	}

	result := models.GardenPartyBuildStatus{
		JobID:     bs.JobID,
		Status:    bs.Status,
		Steps:     steps,
		StartedAt: bs.StartedAt,
		EndedAt:   bs.EndedAt,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
