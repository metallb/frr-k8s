// SPDX-License-Identifier:Apache-2.0

package collector

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"text/template"

	"github.com/go-kit/log"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// familyPrefixes holds distinct per-family counts so the test detects
// swapped address families or announced/received counters.
type familyPrefixes struct {
	AFI                 string
	Announced, Received int
}

var (
	metricsTmpl = scrapeSuccessText("bgp", 1) + `
	# HELP frrk8s_bgp_announced_prefixes_total Number of prefixes currently being advertised on the BGP session
	# TYPE frrk8s_bgp_announced_prefixes_total gauge
	frrk8s_bgp_announced_prefixes_total{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .AnnouncedPrefixes }}
	# HELP frrk8s_bgp_family_announced_prefixes Number of prefixes currently being advertised on the BGP session for one address family
	# TYPE frrk8s_bgp_family_announced_prefixes gauge
	{{ range .Families }}frrk8s_bgp_family_announced_prefixes{afi="{{ .AFI }}", peer="{{ $.NeighborIP }}", safi="unicast", vrf="{{ $.NeighborVRF }}"} {{ .Announced }}
	{{ end }}# HELP frrk8s_bgp_family_received_prefixes Number of prefixes currently being received on the BGP session for one address family
	# TYPE frrk8s_bgp_family_received_prefixes gauge
	{{ range .Families }}frrk8s_bgp_family_received_prefixes{afi="{{ .AFI }}", peer="{{ $.NeighborIP }}", safi="unicast", vrf="{{ $.NeighborVRF }}"} {{ .Received }}
	{{ end }}
	# HELP frrk8s_bgp_keepalives_received Number of BGP keepalive messages received
	# TYPE frrk8s_bgp_keepalives_received counter
	frrk8s_bgp_keepalives_received{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .KeepalivesReceived }}
	# HELP frrk8s_bgp_keepalives_sent Number of BGP keepalive messages sent
	# TYPE frrk8s_bgp_keepalives_sent counter
	frrk8s_bgp_keepalives_sent{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .KeepalivesSent }}
	# HELP frrk8s_bgp_notifications_sent Number of BGP notification messages sent
	# TYPE frrk8s_bgp_notifications_sent counter
	frrk8s_bgp_notifications_sent{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .NotificationsSent }}
	# HELP frrk8s_bgp_opens_received Number of BGP open messages received
	# TYPE frrk8s_bgp_opens_received counter
	frrk8s_bgp_opens_received{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .OpensReceived }}
	# HELP frrk8s_bgp_opens_sent Number of BGP open messages sent
	# TYPE frrk8s_bgp_opens_sent counter
	frrk8s_bgp_opens_sent{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .OpensSent }}
	# HELP frrk8s_bgp_received_prefixes_total Number of prefixes currently being received on the BGP session
	# TYPE frrk8s_bgp_received_prefixes_total gauge
	frrk8s_bgp_received_prefixes_total{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .ReceivedPrefixes }}
	# HELP frrk8s_bgp_route_refresh_sent Number of BGP route refresh messages sent
	# TYPE frrk8s_bgp_route_refresh_sent counter
	frrk8s_bgp_route_refresh_sent{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .RouteRefreshSent }}
	# HELP frrk8s_bgp_session_up BGP session state (1 is up, 0 is down)
	# TYPE frrk8s_bgp_session_up gauge
	frrk8s_bgp_session_up{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .SessionUp }}
	# HELP frrk8s_bgp_total_received Number of total BGP messages received
	# TYPE frrk8s_bgp_total_received counter
	frrk8s_bgp_total_received{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .TotalReceived }}
	# HELP frrk8s_bgp_total_sent Number of total BGP messages sent
	# TYPE frrk8s_bgp_total_sent counter
	frrk8s_bgp_total_sent{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .TotalSent }}
	# HELP frrk8s_bgp_updates_total Number of BGP UPDATE messages sent
	# TYPE frrk8s_bgp_updates_total counter
	frrk8s_bgp_updates_total{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .UpdatesTotal }}
	# HELP frrk8s_bgp_updates_total_received Number of BGP UPDATE messages received
	# TYPE frrk8s_bgp_updates_total_received counter
	frrk8s_bgp_updates_total_received{peer="{{ .NeighborIP }}", vrf="{{ .NeighborVRF }}"} {{ .UpdatesTotalReceived }}
	`

	tests = []struct {
		desc                 string
		vtyshOutput          string
		neighborIP           string
		neighborVRF          string
		families             []familyPrefixes
		announcedPrefixes    int
		receivedPrefixes     int
		sessionUp            int
		updatesTotal         int
		updatesTotalReceived int
		keepalivesSent       int
		keepalivesReceived   int
		opensSent            int
		opensReceived        int
		routeRefreshSent     int
		notificationsSent    int
		totalSent            int
		totalReceived        int
	}{
		{
			desc:                 "Output contains only IPv4 advertisements",
			vtyshOutput:          neighborsIPv4Only,
			neighborIP:           "172.18.0.4",
			neighborVRF:          "default",
			families:             []familyPrefixes{{AFI: "ipv4", Announced: 3, Received: 2}},
			announcedPrefixes:    3,
			receivedPrefixes:     2,
			sessionUp:            1,
			updatesTotal:         3,
			updatesTotalReceived: 3,
			keepalivesSent:       4,
			keepalivesReceived:   4,
			opensSent:            1,
			opensReceived:        1,
			routeRefreshSent:     5,
			notificationsSent:    2,
			totalSent:            15,
			totalReceived:        15,
		},
		{
			desc:                 "Output contains mixed IPv4 and IPv6 advertisements",
			vtyshOutput:          neighborsDual,
			neighborIP:           "172.18.0.4",
			neighborVRF:          "default",
			families:             []familyPrefixes{{AFI: "ipv4", Announced: 3, Received: 2}, {AFI: "ipv6", Announced: 5, Received: 4}},
			announcedPrefixes:    8,
			receivedPrefixes:     6,
			sessionUp:            1,
			updatesTotal:         3,
			updatesTotalReceived: 3,
			keepalivesSent:       4,
			keepalivesReceived:   4,
			opensSent:            1,
			opensReceived:        1,
			routeRefreshSent:     5,
			notificationsSent:    2,
			totalSent:            15,
			totalReceived:        15,
		},
	}
	neighborsIPv4Only = `
	{
		"172.18.0.4":{
		  "remoteAs":64512,
		  "localAs":64513,
		  "nbrExternalLink":true,
		  "hostname":"bgpd",
		  "bgpVersion":4,
		  "remoteRouterId":"172.18.0.4",
		  "localRouterId":"172.18.0.3",
		  "bgpState":"Established",
		  "bgpTimerUpMsec":1082000,
		  "bgpTimerUpString":"00:18:02",
		  "bgpTimerUpEstablishedEpoch":1632032518,
		  "bgpTimerLastRead":2000,
		  "bgpTimerLastWrite":2000,
		  "bgpInUpdateElapsedTimeMsecs":1081000,
		  "bgpTimerHoldTimeMsecs":180000,
		  "bgpTimerKeepAliveIntervalMsecs":60000,
		  "neighborCapabilities":{
			"4byteAs":"advertisedAndReceived",
			"addPath":{
			  "ipv4Unicast":{
				"rxAdvertisedAndReceived":true
			  }
			},
			"routeRefresh":"advertisedAndReceivedOldNew",
			"multiprotocolExtensions":{
			  "ipv4Unicast":{
				"advertisedAndReceived":true
			  }
			},
			"hostName":{
			  "advHostName":"kind-control-plane",
			  "advDomainName":"n\/a",
			  "rcvHostName":"bgpd",
			  "rcvDomainName":"n\/a"
			},
			"gracefulRestart":"advertisedAndReceived",
			"gracefulRestartRemoteTimerMsecs":120000,
			"addressFamiliesByPeer":"none"
		  },
		  "gracefulRestartInfo":{
			"endOfRibSend":{
			  "ipv4Unicast":true
			},
			"endOfRibRecv":{
			  "ipv4Unicast":true
			},
			"localGrMode":"Helper*",
			"remoteGrMode":"Helper",
			"rBit":true,
			"timers":{
			  "configuredRestartTimer":120,
			  "receivedRestartTimer":120
			},
			"ipv4Unicast":{
			  "fBit":false,
			  "endOfRibStatus":{
				"endOfRibSend":true,
				"endOfRibSentAfterUpdate":true,
				"endOfRibRecv":true
			  },
			  "timers":{
				"stalePathTimer":360
			  }
			}
		  },
		  "messageStats":{
			"depthInq":0,
			"depthOutq":0,
			"opensSent":1,
			"opensRecv":1,
			"notificationsSent":2,
			"notificationsRecv":2,
			"updatesSent":3,
			"updatesRecv":3,
			"keepalivesSent":4,
			"keepalivesRecv":4,
			"routeRefreshSent":5,
			"routeRefreshRecv":5,
			"capabilitySent":0,
			"capabilityRecv":0,
			"totalSent":15,
			"totalRecv":15
		  },
		  "minBtwnAdvertisementRunsTimerMsecs":0,
		  "addressFamilyInfo":{
			"ipv4Unicast":{
			  "updateGroupId":1,
			  "subGroupId":1,
			  "packetQueueLength":0,
			  "commAttriSentToNbr":"extendedAndStandard",
			  "acceptedPrefixCounter":2,
			  "sentPrefixCounter":3
			}
		  },
		  "connectionsEstablished":1,
		  "connectionsDropped":0,
		  "lastResetTimerMsecs":1083000,
		  "lastResetDueTo":"Waiting for peer OPEN",
		  "lastResetCode":32,
		  "hostLocal":"172.18.0.3",
		  "portLocal":42692,
		  "hostForeign":"172.18.0.4",
		  "portForeign":179,
		  "nexthop":"172.18.0.3",
		  "nexthopGlobal":"fc00:f853:ccd:e793::3",
		  "nexthopLocal":"fe80::42:acff:fe12:3",
		  "bgpConnection":"sharedNetwork",
		  "connectRetryTimer":120,
		  "estimatedRttInMsecs":2,
		  "readThread":"on",
		  "writeThread":"on"
		}
	  }	  
	`
	neighborsDual = `
	{
		"172.18.0.4":{
		  "remoteAs":64512,
		  "localAs":64513,
		  "nbrExternalLink":true,
		  "hostname":"bgpd",
		  "bgpVersion":4,
		  "remoteRouterId":"172.18.0.4",
		  "localRouterId":"172.18.0.3",
		  "bgpState":"Established",
		  "bgpTimerUpMsec":1082000,
		  "bgpTimerUpString":"00:18:02",
		  "bgpTimerUpEstablishedEpoch":1632032518,
		  "bgpTimerLastRead":2000,
		  "bgpTimerLastWrite":2000,
		  "bgpInUpdateElapsedTimeMsecs":1081000,
		  "bgpTimerHoldTimeMsecs":180000,
		  "bgpTimerKeepAliveIntervalMsecs":60000,
		  "neighborCapabilities":{
			"4byteAs":"advertisedAndReceived",
			"addPath":{
			  "ipv4Unicast":{
				"rxAdvertisedAndReceived":true
			  },
			  "ipv6Unicast":{
				"rxAdvertisedAndReceived":true
			  }
			},
			"routeRefresh":"advertisedAndReceivedOldNew",
			"multiprotocolExtensions":{
			  "ipv4Unicast":{
				"advertisedAndReceived":true
			  },
			  "ipv6Unicast":{
				"advertisedAndReceived":true
			  }
			},
			"hostName":{
			  "advHostName":"kind-control-plane",
			  "advDomainName":"n\/a",
			  "rcvHostName":"bgpd",
			  "rcvDomainName":"n\/a"
			},
			"gracefulRestart":"advertisedAndReceived",
			"gracefulRestartRemoteTimerMsecs":120000,
			"addressFamiliesByPeer":"none"
		  },
		  "gracefulRestartInfo":{
			"endOfRibSend":{
			  "ipv4Unicast":true,
			  "ipv6Unicast":true
			},
			"endOfRibRecv":{
			  "ipv4Unicast":true,
			  "ipv6Unicast":true
			},
			"localGrMode":"Helper*",
			"remoteGrMode":"Helper",
			"rBit":true,
			"timers":{
			  "configuredRestartTimer":120,
			  "receivedRestartTimer":120
			},
			"ipv4Unicast":{
			  "fBit":false,
			  "endOfRibStatus":{
				"endOfRibSend":true,
				"endOfRibSentAfterUpdate":true,
				"endOfRibRecv":true
			  },
			  "timers":{
				"stalePathTimer":360
			  }
			},
			"ipv6Unicast":{
			  "fBit":false,
			  "endOfRibStatus":{
				"endOfRibSend":true,
				"endOfRibSentAfterUpdate":true,
				"endOfRibRecv":true
			  },
			  "timers":{
				"stalePathTimer":360
			  }
			}
		  },
		  "messageStats":{
			"depthInq":0,
			"depthOutq":0,
			"opensSent":1,
			"opensRecv":1,
			"notificationsSent":2,
			"notificationsRecv":2,
			"updatesSent":3,
			"updatesRecv":3,
			"keepalivesSent":4,
			"keepalivesRecv":4,
			"routeRefreshSent":5,
			"routeRefreshRecv":5,
			"capabilitySent":0,
			"capabilityRecv":0,
			"totalSent":15,
			"totalRecv":15
		  },
		  "minBtwnAdvertisementRunsTimerMsecs":0,
		  "addressFamilyInfo":{
			"ipv4Unicast":{
			  "updateGroupId":1,
			  "subGroupId":1,
			  "packetQueueLength":0,
			  "commAttriSentToNbr":"extendedAndStandard",
			  "acceptedPrefixCounter":2,
			  "sentPrefixCounter":3
			},
			"ipv6Unicast":{
			  "peerGroupMember":"uplink",
			  "updateGroupId":2,
			  "subGroupId":2,
			  "packetQueueLength":0,
			  "commAttriSentToNbr":"extendedAndStandard",
			  "outboundPathPolicyConfig":true,
			  "outgoingUpdatePrefixFilterList":"only-host-prefixes",
			  "acceptedPrefixCounter":4,
			  "sentPrefixCounter":5
			}
		  },
		  "connectionsEstablished":1,
		  "connectionsDropped":0,
		  "lastResetTimerMsecs":1083000,
		  "lastResetDueTo":"Waiting for peer OPEN",
		  "lastResetCode":32,
		  "hostLocal":"172.18.0.3",
		  "portLocal":42692,
		  "hostForeign":"172.18.0.4",
		  "portForeign":180,
		  "nexthop":"172.18.0.3",
		  "nexthopGlobal":"fc00:f853:ccd:e793::3",
		  "nexthopLocal":"fe80::42:acff:fe12:3",
		  "bgpConnection":"sharedNetwork",
		  "connectRetryTimer":120,
		  "estimatedRttInMsecs":2,
		  "readThread":"on",
		  "writeThread":"on"
		}
	  }	  
	`
	vrfVtysh = `{
  "vrfs":{
    "default":{
      "type":"DFLT",
      "vrfId":0,
      "routerId":"172.18.0.2",
      "numConfiguredPeers":1,
      "numEstablishedPeers":1,
      "l3vni":0,
      "rmac":"00:00:00:00:00:00",
      "interface":"unknown"
    },
    "red":{
      "type":"VRF",
      "vrfId":3,
      "routerId":"172.31.0.2",
      "numConfiguredPeers":1,
      "numEstablishedPeers":1,
      "l3vni":0,
      "rmac":"00:00:00:00:00:00",
      "interface":"unknown"
    }
  },
  "totalVrfs":2
}`
)

func TestCollect(t *testing.T) {
	for _, tc := range tests {
		t.Run(tc.desc, func(t *testing.T) {
			tmpl, err := template.New(tc.desc).Parse(metricsTmpl)
			if err != nil {
				t.Errorf("expected no error but got %s", err)
			}

			var w bytes.Buffer
			err = tmpl.Execute(&w, map[string]interface{}{
				"NeighborIP":           tc.neighborIP,
				"NeighborVRF":          tc.neighborVRF,
				"Families":             tc.families,
				"AnnouncedPrefixes":    tc.announcedPrefixes,
				"ReceivedPrefixes":     tc.receivedPrefixes,
				"SessionUp":            tc.sessionUp,
				"UpdatesTotal":         tc.updatesTotal,
				"UpdatesTotalReceived": tc.updatesTotalReceived,
				"KeepalivesReceived":   tc.keepalivesReceived,
				"KeepalivesSent":       tc.keepalivesSent,
				"NotificationsSent":    tc.notificationsSent,
				"OpensReceived":        tc.opensReceived,
				"OpensSent":            tc.opensSent,
				"RouteRefreshSent":     tc.routeRefreshSent,
				"TotalReceived":        tc.totalReceived,
				"TotalSent":            tc.totalSent,
			})

			if err != nil {
				t.Errorf("expected no error but got %s", err)
			}

			l := log.NewNopLogger()
			collector := mocknewBGP(l)
			cmdOutput := map[string]string{
				"show bgp vrfs json": vrfVtysh,
				"show bgp vrf all neighbors json": `{
					"default": ` + tc.vtyshOutput + `,
					"red": {"vrfId":3,"vrfName":"red"}
				}`,
			}
			collector.frrCli = func(args string) (string, error) {
				res, ok := cmdOutput[args]
				if !ok {
					return "{}", nil
				}
				return res, nil
			}
			buf := bytes.NewReader(w.Bytes())
			err = testutil.CollectAndCompare(collector, buf)
			if err != nil {
				t.Errorf("expected no error but got %s", err)
			}
		})
	}
}

func TestBGPSessionLabelsForSamePeerAcrossVRFs(t *testing.T) {
	t.Parallel()

	c := mocknewBGP(log.NewNopLogger())
	c.frrCli = func(command string) (string, error) {
		switch command {
		case "show bgp vrfs json":
			return `{"vrfs":{"default":{},"blue":{},"red":{}}}`, nil
		case "show bgp vrf all neighbors json":
			return `{
				"default":{"vrfId":0,"vrfName":"default","192.0.2.1":{"bgpState":"Established"}},
				"blue":{"vrfId":5,"vrfName":"blue","192.0.2.1":{"bgpState":"Idle"}},
				"red":{"vrfId":6,"vrfName":"red"}
			}`, nil
		default:
			return "", fmt.Errorf("unexpected command %q", command)
		}
	}
	expected := `
# HELP frrk8s_bgp_session_up BGP session state (1 is up, 0 is down)
# TYPE frrk8s_bgp_session_up gauge
frrk8s_bgp_session_up{peer="192.0.2.1",vrf="default"} 1
frrk8s_bgp_session_up{peer="192.0.2.1",vrf="blue"} 0
` + scrapeSuccessText("bgp", 1)
	if err := testutil.CollectAndCompare(c, strings.NewReader(expected), "frrk8s_bgp_session_up", "frrk8s_scrape_success"); err != nil {
		t.Fatal(err)
	}
}
