// SPDX-License-Identifier:Apache-2.0

package tests

import (
	"github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.universe.tf/e2etest/pkg/executor"
	frrconfig "go.universe.tf/e2etest/pkg/frr/config"
	"go.universe.tf/e2etest/pkg/frr/container"
	"go.universe.tf/e2etest/pkg/ipfamily"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientset "k8s.io/client-go/kubernetes"

	frrk8sv1beta1 "github.com/metallb/frr-k8s/api/v1beta1"
	"github.com/metallb/frrk8stests/pkg/config"
	"github.com/metallb/frrk8stests/pkg/dump"
	"github.com/metallb/frrk8stests/pkg/infra"
	"github.com/metallb/frrk8stests/pkg/k8s"
	"github.com/metallb/frrk8stests/pkg/k8sclient"
)

var _ = ginkgo.Describe("Restart of an FRR daemon", func() {
	var cs clientset.Interface

	defer ginkgo.GinkgoRecover()
	updater, err := config.NewUpdater()
	Expect(err).NotTo(HaveOccurred())
	reporter := dump.NewK8sReporter(k8s.FRRK8sNamespace)

	ginkgo.AfterEach(func() {
		if ginkgo.CurrentSpecReport().Failed() {
			testName := ginkgo.CurrentSpecReport().LeafNodeText
			dump.K8sInfo(testName, reporter)
			dump.BGPInfo(testName, infra.FRRContainers, cs)
		}
	})

	ginkgo.BeforeEach(func() {
		ginkgo.By("Clearing any previous configuration")

		for _, c := range infra.FRRContainers {
			err := c.UpdateConfigFile(frrconfig.Empty)
			Expect(err).NotTo(HaveOccurred())
		}
		err := updater.Clean()
		Expect(err).NotTo(HaveOccurred())

		cs = k8sclient.New()
	})

	ginkgo.DescribeTable("A configuration created while bgpd is down is applied", func(ipFam ipfamily.Family, prefix string) {
		frrs := config.ContainersForVRF(infra.FRRContainers, "")

		ginkgo.By("pairing with nodes")
		for _, c := range frrs {
			err := container.PairWithNodes(cs, c, ipFam, func(frr *container.FRR) {
				if ipFam == ipfamily.IPv6 {
					frr.NeighborConfig.ToAdvertiseV6 = []string{prefix}
					return
				}
				frr.NeighborConfig.ToAdvertiseV4 = []string{prefix}
			})
			Expect(err).NotTo(HaveOccurred())
		}

		peersConfig := config.PeersForContainers(frrs, ipFam, config.EnableReceiveAllowAll)
		frrConfig := frrk8sv1beta1.FRRConfiguration{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test",
				Namespace: k8s.FRRK8sNamespace,
			},
			Spec: frrk8sv1beta1.FRRConfigurationSpec{
				BGP: frrk8sv1beta1.BGPConfig{
					Routers: []frrk8sv1beta1.Router{
						{
							ASN:       infra.FRRK8sASN,
							Neighbors: config.NeighborsFromPeers(peersConfig.PeersV4, peersConfig.PeersV6),
						},
					},
				},
			},
		}

		pods, err := k8s.FRRK8sPods(cs)
		Expect(err).NotTo(HaveOccurred())

		// watchfrr starts a daemon again 5 seconds after it went away. The
		// configuration is created right after the kill, so its reload runs
		// while bgpd is down.
		ginkgo.By("killing bgpd")
		for _, pod := range pods {
			exc := executor.ForPod(pod.Namespace, pod.Name, k8s.FRRContainerName)
			out, err := exc.Exec("sh", "-c", "kill -KILL $(pidof bgpd)")
			Expect(err).NotTo(HaveOccurred(), out)
		}

		err = updater.Update(peersConfig.Secrets, frrConfig)
		Expect(err).NotTo(HaveOccurred())

		nodes, err := k8s.Nodes(cs)
		Expect(err).NotTo(HaveOccurred())

		for _, c := range frrs {
			ValidateFRRPeeredWithNodes(nodes, c, ipFam)
		}

		ginkgo.By("validating")
		for _, c := range frrs {
			ValidateNodesHaveRoutes(pods, *c, prefix)
		}
	},
		ginkgo.Entry("IPV4", ipfamily.IPv4, "192.168.2.0/24"),
		ginkgo.Entry("IPV6", ipfamily.IPv6, "fc00:f853:ccd:e799::/64"),
	)
})
