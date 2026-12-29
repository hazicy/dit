package model

// Profile is a stable user configuration identity, separate from the
// subscription that supplies its configuration. A subscription refresh never
// changes the profile ID or its remembered choices.
type Profile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Subscription string `json:"subscription"`
}

// ProfileState is a coherent snapshot for native clients. Revision changes
// whenever the active profile changes, including switching back to a prior ID.
type ProfileState struct {
	ActiveID           string    `json:"activeId"`
	ActiveSubscription string    `json:"activeSubscription"`
	Revision           uint64    `json:"revision"`
	Profiles           []Profile `json:"profiles"`
}
