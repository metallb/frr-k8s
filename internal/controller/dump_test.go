// SPDX-License-Identifier:Apache-2.0

package controller

import (
	"strings"
	"testing"

	frrk8sv1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	"github.com/metallb/frr-k8s/internal/frr"
)

func TestDumpsDoNotLeakPasswords(t *testing.T) {
	const secret = "s3cr3t-bgp-password"

	k8sConfigs := frrk8sv1beta1.FRRConfigurationList{
		Items: []frrk8sv1beta1.FRRConfiguration{
			{
				Spec: frrk8sv1beta1.FRRConfigurationSpec{
					BGP: frrk8sv1beta1.BGPConfig{
						Routers: []frrk8sv1beta1.Router{
							{
								ASN:       65000,
								Neighbors: []frrk8sv1beta1.Neighbor{{ASN: 65001, Address: "10.0.0.1", Password: secret}},
							},
						},
					},
					Raw: frrk8sv1beta1.RawConfig{
						Config: "router bgp 65000\n neighbor 10.0.0.2 password " + secret + "\n",
					},
				},
			},
		},
	}
	frrConfig := &frr.Config{
		Routers: []*frr.RouterConfig{
			{
				MyASN:     65000,
				Neighbors: []*frr.NeighborConfig{{ASN: "65001", Addr: "10.0.0.1", Password: secret}},
			},
		},
		ExtraConfig: "router bgp 65000\n neighbor 10.0.0.2 password " + secret + "\n",
	}

	dumps := map[string]string{
		"k8s config": dumpK8sConfigs(k8sConfigs),
		"frr config": dumpFRRConfig(frrConfig),
	}
	for name, dump := range dumps {
		if strings.Contains(dump, secret) {
			t.Fatalf("%s dump leaks the password: %s", name, dump)
		}
		if !strings.Contains(dump, "10.0.0.1") || !strings.Contains(dump, "10.0.0.2") {
			t.Fatalf("%s dump is missing the neighbors: %s", name, dump)
		}
	}
	if k8sConfigs.Items[0].Spec.Raw.Config == "" || !strings.Contains(k8sConfigs.Items[0].Spec.Raw.Config, secret) {
		t.Fatalf("the dumped configuration must not be modified")
	}
}
