package k8s

import (
	"context"
	"fmt"
	"log"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// Client wraps the Kubernetes client.
type Client struct {
	clientset *kubernetes.Clientset
	available bool
}

// NewClient creates a new Kubernetes client using in-cluster configuration.
// If not running in-cluster, it returns a client that gracefully reports unknown status.
func NewClient() *Client {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		log.Printf("k8s: not running in-cluster (%v) — health checks will return unknown", err)
		return &Client{available: false}
	}

	clientset, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		log.Printf("k8s: failed to create client (%v) — health checks will return unknown", err)
		return &Client{available: false}
	}

	return &Client{
		clientset: clientset,
		available: true,
	}
}

// PodHealth summarizes the health of pods in a namespace.
type PodHealth struct {
	Total     int
	Ready     int
	Failed    int
	Namespace string
	Status    string // "healthy", "degraded", "unknown"
}

// GetPodHealth lists pods in the given namespace and returns a health summary.
func (c *Client) GetPodHealth(namespace string) PodHealth {
	if !c.available {
		return PodHealth{
			Namespace: namespace,
			Status:    "unknown",
		}
	}

	pods, err := c.clientset.CoreV1().Pods(namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		log.Printf("k8s: failed to list pods in %s: %v", namespace, err)
		return PodHealth{
			Namespace: namespace,
			Status:    "unknown",
		}
	}

	health := PodHealth{
		Namespace: namespace,
		Total:     len(pods.Items),
	}

	for _, pod := range pods.Items {
		switch pod.Status.Phase {
		case corev1.PodFailed:
			health.Failed++
		case corev1.PodRunning:
			if isPodReady(pod) {
				health.Ready++
			}
		case corev1.PodSucceeded:
			// Jobs — count as ready
			health.Ready++
		}
	}

	if health.Total == 0 {
		health.Status = "unknown"
	} else if health.Failed > 0 || health.Ready < health.Total {
		health.Status = "degraded"
	} else {
		health.Status = "healthy"
	}

	return health
}

// isPodReady checks whether all containers in a pod are ready.
func isPodReady(pod corev1.Pod) bool {
	for _, cond := range pod.Status.Conditions {
		if cond.Type == corev1.PodReady {
			return cond.Status == corev1.ConditionTrue
		}
	}
	return false
}

// Available reports whether the Kubernetes client is usable.
func (c *Client) Available() bool {
	return c.available
}

// FormatStatus formats a PodHealth into a display string.
func FormatStatus(h PodHealth) string {
	if h.Status == "unknown" {
		return "unknown"
	}
	return fmt.Sprintf("%d/%d ready", h.Ready, h.Total)
}
