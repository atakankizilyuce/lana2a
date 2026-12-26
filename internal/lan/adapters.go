package lan

import "net"

// EligibleAdapters applies the same checks as Start without joining multicast
// or advertising any identity. Only the user can decide which LAN to trust.
func EligibleAdapters() ([]string, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, iface := range interfaces {
		if _, err := localPrefix(&iface); err == nil {
			names = append(names, iface.Name)
		}
	}
	return names, nil
}
