package aws

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/amplify"
	amplifyTypes "github.com/aws/aws-sdk-go-v2/service/amplify/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// AmplifyClient wraps cross-account Amplify API access.
type AmplifyClient struct {
	appID            string
	region           string
	crossAccountRole string
}

// NewAmplifyClient creates a new cross-account Amplify client.
func NewAmplifyClient(appID, region, roleARN string) *AmplifyClient {
	return &AmplifyClient{
		appID:            appID,
		region:           region,
		crossAccountRole: roleARN,
	}
}

// client returns an Amplify service client using cross-account AssumeRole credentials.
func (c *AmplifyClient) client(ctx context.Context) (*amplify.Client, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(c.region))
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}

	stsClient := sts.NewFromConfig(cfg)
	creds := stscreds.NewAssumeRoleProvider(stsClient, c.crossAccountRole)
	cfg.Credentials = aws.NewCredentialsCache(creds)

	return amplify.NewFromConfig(cfg), nil
}

// UpdateEnvVar updates an environment variable on the Amplify app.
func (c *AmplifyClient) UpdateEnvVar(ctx context.Context, key, value string) error {
	client, err := c.client(ctx)
	if err != nil {
		return err
	}

	_, err = client.UpdateApp(ctx, &amplify.UpdateAppInput{
		AppId:                &c.appID,
		EnvironmentVariables: map[string]string{key: value},
	})
	if err != nil {
		return fmt.Errorf("updating env var %s: %w", key, err)
	}
	return nil
}

// StartBuild triggers a release build on the given branch. Returns the job ID.
func (c *AmplifyClient) StartBuild(ctx context.Context, branchName string) (string, error) {
	client, err := c.client(ctx)
	if err != nil {
		return "", err
	}

	jobType := amplifyTypes.JobTypeRelease
	out, err := client.StartJob(ctx, &amplify.StartJobInput{
		AppId:      &c.appID,
		BranchName: &branchName,
		JobType:    jobType,
	})
	if err != nil {
		return "", fmt.Errorf("starting build: %w", err)
	}
	return *out.JobSummary.JobId, nil
}

// BuildStatus holds the normalized status of an Amplify build.
type BuildStatus struct {
	JobID     string
	Status    string // "PENDING","PROVISIONING","RUNNING","SUCCEED","FAILED","CANCELLING","CANCELLED"
	Steps     []BuildStep
	StartedAt string
	EndedAt   string
}

// BuildStep is a single step in an Amplify build.
type BuildStep struct {
	Name      string
	Status    string // "PENDING","RUNNING","SUCCEED","FAILED"
	DurationS int
}

// GetBuildStatus fetches the current status of an Amplify build job.
func (c *AmplifyClient) GetBuildStatus(ctx context.Context, branchName, jobID string) (*BuildStatus, error) {
	client, err := c.client(ctx)
	if err != nil {
		return nil, err
	}

	out, err := client.GetJob(ctx, &amplify.GetJobInput{
		AppId:      &c.appID,
		BranchName: &branchName,
		JobId:      &jobID,
	})
	if err != nil {
		return nil, fmt.Errorf("getting job %s: %w", jobID, err)
	}

	bs := &BuildStatus{
		JobID:  jobID,
		Status: string(out.Job.Summary.Status),
	}
	if out.Job.Summary.StartTime != nil {
		bs.StartedAt = out.Job.Summary.StartTime.Format("2006-01-02T15:04:05Z07:00")
	}
	if out.Job.Summary.EndTime != nil {
		bs.EndedAt = out.Job.Summary.EndTime.Format("2006-01-02T15:04:05Z07:00")
	}

	for _, step := range out.Job.Steps {
		dur := 0
		if step.StartTime != nil && step.EndTime != nil {
			dur = int(step.EndTime.Sub(*step.StartTime).Seconds())
		}
		stepName := ""
		if step.StepName != nil {
			stepName = *step.StepName
		}
		bs.Steps = append(bs.Steps, BuildStep{
			Name:      stepName,
			Status:    string(step.Status),
			DurationS: dur,
		})
	}

	return bs, nil
}

// GetCurrentEnvVar fetches the current value of an environment variable from the Amplify app.
func (c *AmplifyClient) GetCurrentEnvVar(ctx context.Context, key string) (string, error) {
	client, err := c.client(ctx)
	if err != nil {
		return "", err
	}

	out, err := client.GetApp(ctx, &amplify.GetAppInput{
		AppId: &c.appID,
	})
	if err != nil {
		return "", fmt.Errorf("getting app: %w", err)
	}
	return out.App.EnvironmentVariables[key], nil
}
