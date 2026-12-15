package model

type LoadBalancingBlueprint struct {
	Nodes []LoadBalancingRouteNode `json:"nodes"`
	Edges []LoadBalancingRouteEdge `json:"edges"`
}

type LoadBalancingRouteNode struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Label         string `json:"label,omitempty"`
	ProviderID    int64  `json:"providerId,omitempty"`
	Condition     string `json:"condition,omitempty"`
	Failures      int64  `json:"failures,omitempty"`
	WindowSeconds int64  `json:"windowSeconds,omitempty"`
	Retries       int64  `json:"retries,omitempty"`
	X             int64  `json:"x"`
	Y             int64  `json:"y"`
	Weight        int64  `json:"weight,omitempty"`
	Order         int64  `json:"order,omitempty"`
	Enabled       bool   `json:"enabled"`
}

type LoadBalancingRouteEdge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Output    string `json:"output,omitempty"`
	Condition string `json:"condition,omitempty"`
}
