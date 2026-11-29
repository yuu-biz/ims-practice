package hss

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fiorix/go-diameter/v4/diam"

	"github.com/yuu-biz/ims-practice/internal/cx"
	"github.com/yuu-biz/ims-practice/internal/diameter"
	"github.com/yuu-biz/ims-practice/internal/ims"
	"github.com/yuu-biz/ims-practice/internal/mmtel"
	"github.com/yuu-biz/ims-practice/internal/sh"
)

// listLimit bounds one page of the subscriptions, and is the page an
// operator who asks for no limit gets.
const listLimit = 1000

// maxRequestBody bounds the body of a POST; a subscription is far
// smaller.
const maxRequestBody = 64 << 10

// subscriptionRequest is a new subscription in the provisioning API.
// The fields have the names of the configuration file, except Tel: a
// form that adds a subscriber with a telephone number can give the tel
// URI apart, and it joins the public identities after the others.
type subscriptionRequest struct {
	PrivateIdentity  string      `json:"private_identity"`
	PublicIdentities []string    `json:"public_identities"`
	BarredIdentities []string    `json:"barred_identities,omitempty"`
	Password         string      `json:"password,omitempty"`
	AKA              *akaRequest `json:"aka,omitempty"`
	Tel              string      `json:"tel,omitempty"` // such as tel:+12025550109
	// UtPassword lets the user change the supplementary services over
	// Ut; without it the XCAP server answers 403 (TS 24.623 5.3.2.3).
	UtPassword string `json:"ut_password,omitempty"`
	// MMTelServices is the first MMTelServices document, as XML text.
	// Without it the subscription gets Config.MMTelServices.
	MMTelServices string `json:"mmtel_services,omitempty"`
	// CustomizedAlertingTone provisions CAT (TS 24.182 4.5.2).
	CustomizedAlertingTone *mmtel.CustomizedAlertingTone `json:"customized_alerting_tone,omitempty"`
	// TestUser marks the subscription as one the operator keeps for
	// trying features out (Subscription.TestUser).
	TestUser bool `json:"test_user,omitempty"`
	// ServiceProfile names the service profile of the subscription, one
	// of those of the configuration. Without it the subscription takes
	// the profile of its kind of user.
	ServiceProfile string `json:"service_profile,omitempty"`
	// RepositoryData is the Sh repository data of the subscription as it
	// is to be stored, which a PUT that puts an archive back carries. It
	// takes the place of MMTelServices, UtPassword and
	// CustomizedAlertingTone, so a request carries either it or those. An
	// empty array, which is not the same as leaving the field out, asks
	// for a subscription with no repository data at all.
	//
	// It carries no omitempty, so that the export, which writes this
	// type out, tells those two apart: a subscription that holds no
	// repository data goes out as an empty array and comes back as one
	// (exportSubscriptions).
	RepositoryData []repositoryDataRequest `json:"repository_data"`
}

// repositoryDataRequest is one piece of the Sh repository data in the
// provisioning API: the Service-Indication it is stored under and the
// data as XML text (TS 29.328 7.4). The HSS stores the data without
// reading it. There is no sequence number: the HSS gives new data 0 and
// counts the updates itself (TS 29.328 6.1.2.1).
type repositoryDataRequest struct {
	ServiceIndication string `json:"service_indication"`
	ServiceData       string `json:"service_data"`
}

// akaRequest is the AKA credentials of a new subscription, in the form
// of ParseAKACredentials.
type akaRequest struct {
	K   string `json:"k"`
	OPc string `json:"opc"`
	AMF string `json:"amf,omitempty"`
	SQN string `json:"sqn,omitempty"`
}

func (r subscriptionRequest) subscription(config Config) (Subscription, error) {
	s := Subscription{PrivateIdentity: r.PrivateIdentity, PublicIdentities: r.PublicIdentities, BarredIdentities: r.BarredIdentities, Password: r.Password,
		TestUser: r.TestUser, ServiceProfile: r.ServiceProfile}
	if len(s.BarredIdentities) == 0 {
		// An empty array and no field at all both bar nothing, so they are
		// one subscription: a PUT of either over the other answers
		// unchanged (sameSubscription). An empty repository_data is not
		// read this way; it asks for a subscription with no repository
		// data (repositoryData).
		s.BarredIdentities = nil
	}
	if err := config.CheckServiceProfile(r.ServiceProfile); err != nil {
		return Subscription{}, err
	}
	data, err := r.repositoryData(config)
	if err != nil {
		return Subscription{}, err
	}
	s.RepositoryData = data
	if r.AKA != nil {
		creds, err := ParseAKACredentials(r.AKA.K, r.AKA.OPc, r.AKA.AMF, r.AKA.SQN)
		if err != nil {
			return Subscription{}, err
		}
		s.AKA = creds
	}
	if r.Tel != "" {
		if !strings.HasPrefix(r.Tel, "tel:") {
			return Subscription{}, fmt.Errorf("tel: %q is not a tel URI", r.Tel)
		}
		s.PublicIdentities = append(slices.Clone(s.PublicIdentities), r.Tel)
	}
	return s, s.Validate()
}

// repositoryData is the repository data that the request asks the HSS
// to store: the pieces it carries as repository_data, or else what the
// HSS makes of mmtel_services, ut_password and
// customized_alerting_tone, which is the MMTelServices document of the
// configuration for a request that carries none of the three. A request
// that carries repository_data and one of the three asks for the data in
// two ways at once, and is refused rather than having one of them
// quietly dropped.
func (r subscriptionRequest) repositoryData(config Config) ([]sh.TransparentData, error) {
	if r.RepositoryData == nil {
		return config.RepositoryData(r.PrivateIdentity, r.MMTelServices, r.UtPassword, r.CustomizedAlertingTone)
	}
	if r.MMTelServices != "" || r.UtPassword != "" || r.CustomizedAlertingTone != nil {
		return nil, errors.New("repository_data: not with mmtel_services, ut_password or customized_alerting_tone")
	}
	data := make([]sh.TransparentData, 0, len(r.RepositoryData))
	for _, d := range r.RepositoryData {
		piece := sh.TransparentData{ServiceIndication: d.ServiceIndication}
		if d.ServiceData != "" {
			// Data that is empty is no data; Subscription.Validate refuses it.
			piece.ServiceData = &sh.ServiceData{XML: []byte(d.ServiceData)}
		}
		data = append(data, piece)
	}
	return data, nil
}

// subscriptionResponse is a subscription as the provisioning API shows
// it. It leaves out the password and the AKA keys, which the HSS never
// hands out (it gives the S-CSCF only H(A1) or vectors, TS 29.228 Table
// 6.3.5 and Table 6.3.7). It names the authentication schemes that the
// credentials allow, as SIP-Authentication-Scheme spells them, and adds
// the registration state of TS 29.228 6.1.1.1.
type subscriptionResponse struct {
	PrivateIdentity       string   `json:"private_identity"`
	PublicIdentities      []string `json:"public_identities"`
	BarredIdentities      []string `json:"barred_identities,omitempty"`
	AuthenticationSchemes []string `json:"authentication_schemes"`
	RegistrationState     string   `json:"registration_state"`
	ServerName            string   `json:"server_name,omitempty"`
	// CustomizedAlertingTone is the CAT that the operator provisioned,
	// absent without one.
	CustomizedAlertingTone *mmtel.CustomizedAlertingTone `json:"customized_alerting_tone,omitempty"`
	// TestUser and ServiceProfile are the mark and the profile name of
	// the subscription, absent where it has neither.
	TestUser       bool   `json:"test_user,omitempty"`
	ServiceProfile string `json:"service_profile,omitempty"`
	// EffectiveServiceProfile is the profile that the subscription gets
	// under the settings in force (HSS.serviceProfile): ServiceProfile
	// where it names one, and otherwise the profile of its kind of user,
	// which a reader of the subscription alone cannot name, since the two
	// settings that hold those names change while the HSS runs.
	EffectiveServiceProfile string `json:"effective_service_profile"`
}

func (h *HSS) response(s Subscriber) subscriptionResponse {
	var schemes []string
	if s.Password != "" {
		schemes = append(schemes, cx.SchemeSIPDigest)
	}
	if s.AKA != nil {
		schemes = append(schemes, cx.SchemeDigestAKAv1MD5)
	}
	return subscriptionResponse{
		PrivateIdentity:         s.PrivateIdentity,
		PublicIdentities:        s.PublicIdentities,
		BarredIdentities:        s.BarredIdentities,
		AuthenticationSchemes:   schemes,
		RegistrationState:       s.State.String(),
		ServerName:              s.ServerName,
		TestUser:                s.TestUser,
		ServiceProfile:          s.ServiceProfile,
		EffectiveServiceProfile: h.serviceProfile(s.Subscription),
	}
}

// Provisioning is the HTTP API that adds, shows and removes
// subscriptions, which the Lab uses. It is this
// project's own API, not one of 3GPP: product HSSs have a provisioning
// interface of their own too.
//
//	GET    /subscriptions[?after={impi}&limit={n}]
//	                               one page of the subscriptions
//	GET    /subscriptions/export[?after={impi}&limit={n}]
//	                               one page of them with their
//	                               credentials, one per line
//	GET    /subscriptions/{impi}   one subscription
//	POST   /subscriptions          add one, from a subscriptionRequest
//	PUT    /subscriptions/{impi}[?dry_run=true]
//	                               add one or replace the whole of it,
//	                               from a subscriptionRequest
//	PATCH  /subscriptions/{impi}   change its mark and its service
//	                               profile name alone, from a
//	                               subscriptionPatch
//	DELETE /subscriptions/{impi}   remove one
//	PUT    /subscriptions/{impi}/customized-alerting-tone
//	                               provision or change its CAT, from
//	                               {"tone": "cat1", "active": true}
//
// openapi.yaml, next to this file, describes each route with its bodies
// and answers in OpenAPI 3.1, and the tests check the handler against
// it. An error is the reason as text/plain, which the OAM shows.
//
// Removing a subscription whose user is registered deregisters the user
// at its S-CSCF, which peers reaches. A PUT or a PATCH that changes the
// user profile of such a user pushes the new profile there instead
// (profileChanged, pushProfile). A request whose subscription the HSS
// cannot read or write gets 500 (Internal Server Error).
//
// GET /subscriptions/export is the one route that a private identity
// could stand in the way of. Of two patterns that both match a path,
// the more specific one answers, so the export does, and a subscription
// whose private identity is exactly "export" is the one that no GET of
// a single subscription reaches; the listing, the export itself, the
// PUT, the PATCH and the DELETE all still reach it. A private identity
// is a name with a realm, such as
// 001010000000001@ims.mnc001.mcc001.3gppnetwork.org, so none of a
// network is that word.
//
// A request is carried out to its end once it is read. A client that
// closes its side of the connection after the request, as nc does,
// makes net/http cancel the context of the request, which would stop a
// change between its write and the PPR or RTR that follows it, and fail
// every read of a store that honours the context.
func (h *HSS) Provisioning(peers Peers) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /subscriptions", h.listSubscriptions)
	mux.HandleFunc("GET /subscriptions/export", h.exportSubscriptions)
	mux.HandleFunc("GET /subscriptions/{impi}", h.getSubscription)
	mux.HandleFunc("POST /subscriptions", h.addSubscription)
	mux.HandleFunc("PUT /subscriptions/{impi}", func(w http.ResponseWriter, r *http.Request) {
		h.putSubscription(w, r, peers)
	})
	mux.HandleFunc("PATCH /subscriptions/{impi}", func(w http.ResponseWriter, r *http.Request) {
		h.patchSubscription(w, r, peers)
	})
	mux.HandleFunc("DELETE /subscriptions/{impi}", func(w http.ResponseWriter, r *http.Request) {
		removed, err := h.removeSubscription(r.Context(), peers, r.PathValue("impi"))
		switch {
		case err != nil:
			h.writeStoreFailure(w, err)
		case !removed:
			http.Error(w, "no such subscription", http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("PUT /subscriptions/{impi}/customized-alerting-tone", h.setCustomizedAlertingTone)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(context.WithoutCancel(r.Context())))
	})
}

// setCustomizedAlertingTone provisions or changes the CAT of a
// subscription: the operator does it for the user (TS 24.182 4.5.2),
// as the user has no standard way to set it (4.8). The data gets the
// next sequence number, as a change over Sh would (TS 29.328 6.1.2.1).
func (h *HSS) setCustomizedAlertingTone(w http.ResponseWriter, r *http.Request) {
	impi := r.PathValue("impi")
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	dec.DisallowUnknownFields()
	var t mmtel.CustomizedAlertingTone
	if err := dec.Decode(&t); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, err := CATData(t)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	_, ok, err := h.store.Subscriber(ctx, impi)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	if !ok {
		http.Error(w, "no such subscription", http.StatusNotFound)
		return
	}
	// A swap that lost may have lost to a DELETE of the subscription;
	// then nothing can ever win, so the request ends here.
	if ok, err := h.swapRepositoryData(ctx, impi, data); err != nil {
		h.writeStoreFailure(w, err)
		return
	} else if !ok {
		http.Error(w, "no such subscription", http.StatusNotFound)
		return
	}
	h.log.Info("customized alerting tone", "private_identity", impi, "tone", t.Tone, "active", t.Active)
	writeJSON(w, http.StatusOK, t)
}

// listSubscriptions answers with one page of the subscriptions, in the
// order of their private identities. "after" is the private identity
// the page before it ended at, and "limit" how many to return, at most
// listLimit. While pages are left, the answer carries the query of the
// request for the next one as a Link header with rel="next" (RFC 8288
// 3); the body is the same list of subscriptions whether the request
// pages or not.
func (h *HSS) listSubscriptions(w http.ResponseWriter, r *http.Request) {
	limit, err := pageLimit(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	subs, next, err := h.store.List(r.Context(), r.URL.Query().Get("after"), limit)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	list := []subscriptionResponse{}
	for _, s := range subs {
		resp, err := h.responseWithCAT(r.Context(), s)
		if err != nil {
			h.writeStoreFailure(w, err)
			return
		}
		list = append(list, resp)
	}
	setNextPage(w, next, limit)
	writeJSON(w, http.StatusOK, list)
}

// setNextPage names the page that follows in a Link header with
// rel="next" (RFC 8288 3), and names none once the store has reached
// its last subscriber. The target is the query alone, which is read
// against the request's own URL (RFC 3986 4.2), so that it holds
// wherever the API is reached from and for whichever listing asked:
// the subscriptions and the export page the same way.
func setNextPage(w http.ResponseWriter, next string, limit int) {
	if next == "" {
		return
	}
	query := url.Values{"after": {next}, "limit": {strconv.Itoa(limit)}}
	w.Header().Set("Link", `<?`+query.Encode()+`>; rel="next"`)
}

// pageLimit is how many subscriptions the request asks for: listLimit
// when it names no limit, and never more than that.
func pageLimit(r *http.Request) (int, error) {
	text := r.URL.Query().Get("limit")
	if text == "" {
		return listLimit, nil
	}
	limit, err := strconv.Atoi(text)
	if err != nil || limit < 1 {
		return 0, fmt.Errorf("limit: %q is not a number of subscriptions", text)
	}
	return min(limit, listLimit), nil
}

// ndjsonContentType is the media type of the export: JSON text with one
// value per line, which the operator reads a line at a time.
const ndjsonContentType = "application/x-ndjson"

// exportSubscriptions writes one page of the subscriptions out with
// their credentials, so that an operator can keep an archive of the
// network beside it: the SIP Digest password, K, OPc, the AMF, SQN_HE
// as it stands, and the Sh repository data, the Ut credential and the
// customized alerting tone among it. The rest of the API
// hands out no credential at all, as Cx itself gives the S-CSCF only
// H(A1) or vectors (TS 29.228 Table 6.3.5 and Table 6.3.7). This one
// gives the secrets themselves to whoever reaches the provisioning
// listener, which asks for no authentication.
//
// That is a trade-off of a network for learning, not how an operator
// runs one. The listener is on no address of the host, but the Compose
// project has one network for the IMS nodes and the UE simulators, so a
// UE container reaches it and can read K, OPc and the passwords of
// every subscriber from the export. An operator puts the listener on a
// management network that no UE reaches, and authenticates whoever
// calls it.
//
// Each line is one subscription, written as the body of the PUT that
// puts that very subscription back (subscriptionRequest). An archive
// therefore goes back in with nothing changed, and every line of one
// answers unchanged.
//
// The pages are those of the listing: after, limit and the Link header
// (listSubscriptions, setNextPage). Left out is what the running
// subscriber has rather than what the operator provisioned, the
// registration state and the S-CSCF serving it: a subscription that
// goes back in is Not Registered, and its user registers again. No lock
// is held over the whole store either, so each line is the subscription
// as it stood when that line was written and a page carries the changes
// that landed while it was read.
func (h *HSS) exportSubscriptions(w http.ResponseWriter, r *http.Request) {
	limit, err := pageLimit(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	after := r.URL.Query().Get("after")
	subs, next, err := h.store.List(ctx, after, limit)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	// The repository data of the page is read before the first line goes
	// out, so that a store that fails still answers 500. A failure after
	// a line had gone would leave a body that breaks off, and a reader
	// cannot tell that from the end of a page.
	//
	// The subscriber is read again after its repository data. One that
	// was removed in between is left out: the store answers no repository
	// data for it, and its line would put back a subscription with none.
	// A line can still pair the data before a PUT with the subscriber
	// after it; the next export has them both.
	lines := make([]subscriptionRequest, 0, len(subs))
	for _, listed := range subs {
		data, err := h.store.AllRepositoryData(ctx, listed.PrivateIdentity)
		if err != nil {
			h.writeStoreFailure(w, err)
			return
		}
		s, ok, err := h.store.Subscriber(ctx, listed.PrivateIdentity)
		if err != nil {
			h.writeStoreFailure(w, err)
			return
		}
		if ok {
			lines = append(lines, exported(s, data))
		}
	}
	w.Header().Set("Content-Type", ndjsonContentType)
	// The lines carry the secrets of the subscriptions, which no cache on
	// the way is to keep (RFC 9111 5.2.2.5).
	w.Header().Set("Cache-Control", "no-store")
	setNextPage(w, next, limit)
	enc := json.NewEncoder(w)
	// The repository data is XML, which stays as it is rather than going
	// out with < and > as escapes: the operator reads these lines.
	enc.SetEscapeHTML(false)
	for _, line := range lines {
		// One line at a time, so that the page goes out as it is encoded.
		if err := enc.Encode(line); err != nil {
			// Nobody is reading any more, and the status has gone out.
			h.log.Warn("the export broke off", "private_identity", line.PrivateIdentity, "error", err.Error())
			return
		}
	}
	h.log.Info("subscriptions exported with their credentials", "subscriptions", len(lines), "after", after)
}

// exported is the subscriber s with the repository data it holds, as
// the body of the PUT that puts it back. The credentials are in the
// form that ParseAKACredentials reads, the hexadecimal of the
// configuration file and of the provisioning API.
//
// SQN_HE goes out as aka.sqn, which a PUT reads only where it adds a
// subscription (putSubscription): a subscription that is still there
// keeps the SQN_HE it has, and one that the operator restores from the
// archive starts again at the one the archive holds.
func exported(s Subscriber, data []sh.TransparentData) subscriptionRequest {
	req := subscriptionRequest{
		PrivateIdentity:  s.PrivateIdentity,
		PublicIdentities: s.PublicIdentities,
		BarredIdentities: s.BarredIdentities,
		Password:         s.Password,
		TestUser:         s.TestUser,
		ServiceProfile:   s.ServiceProfile,
		// Never nil: a subscription with no repository data asks for one
		// with none, where leaving the field out would ask for the
		// MMTelServices document of the configuration.
		RepositoryData: make([]repositoryDataRequest, 0, len(data)),
	}
	if s.AKA != nil {
		req.AKA = &akaRequest{
			K:   hex.EncodeToString(s.AKA.K[:]),
			OPc: hex.EncodeToString(s.AKA.OPc[:]),
			AMF: hex.EncodeToString(s.AKA.AMF[:]),
			// SQN is 6 octets (ParseAKACredentials).
			SQN: fmt.Sprintf("%012x", uint64(s.AKA.SQN)),
		}
	}
	for _, d := range data {
		if d.ServiceData == nil {
			continue
		}
		// The sequence number stays here: it counts the updates that the
		// data has had rather than saying what is in it, and data that
		// goes back in starts counting again (sameRepositoryData).
		req.RepositoryData = append(req.RepositoryData,
			repositoryDataRequest{ServiceIndication: d.ServiceIndication, ServiceData: string(d.ServiceData.XML)})
	}
	return req
}

// responseWithCAT is the response for s with the CAT of its repository
// data, so that the Lab shows which tone the callers of the user
// hear.
func (h *HSS) responseWithCAT(ctx context.Context, s Subscriber) (subscriptionResponse, error) {
	resp := h.response(s)
	d, ok, err := h.store.RepositoryData(ctx, s.PrivateIdentity, mmtel.CATServiceIndication)
	if err != nil {
		return subscriptionResponse{}, err
	}
	if ok && d.ServiceData != nil {
		if t, err := mmtel.ParseCustomizedAlertingTone(d.ServiceData.XML); err == nil {
			resp.CustomizedAlertingTone = &t
		}
	}
	return resp, nil
}

func (h *HSS) getSubscription(w http.ResponseWriter, r *http.Request) {
	s, ok, err := h.store.Subscriber(r.Context(), r.PathValue("impi"))
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	if !ok {
		http.Error(w, "no such subscription", http.StatusNotFound)
		return
	}
	resp, err := h.responseWithCAT(r.Context(), s)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *HSS) addSubscription(w http.ResponseWriter, r *http.Request) {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	dec.DisallowUnknownFields()
	var req subscriptionRequest
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sub, err := req.subscription(h.config)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// The lock keeps the Add out of a DELETE of the same subscription on
	// another instance (Store.Add).
	unlock, err := h.lockSubscriber(sub.PrivateIdentity)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	err = h.store.Add(r.Context(), sub)
	unlock()
	if err != nil {
		h.writeAddFailure(w, err)
		return
	}
	h.log.Info("subscription added", "private_identity", sub.PrivateIdentity, "public_identities", sub.PublicIdentities)
	w.Header().Set("Location", "/subscriptions/"+sub.PrivateIdentity)
	writeJSON(w, http.StatusCreated, h.response(Subscriber{Subscription: sub}))
}

// putAnswer is the answer to a PUT of a subscription: what the HSS did,
// or would do on a dry run, and the subscription as it stands
// afterwards.
type putAnswer struct {
	Result       string               `json:"result"`
	Subscription subscriptionResponse `json:"subscription"`
}

// What a PUT did. unchanged means that the stored subscription is the
// one the request carries already, credentials and repository data
// included, which only the HSS can tell: it hands out neither.
const (
	resultCreated   = "created"
	resultUpdated   = "updated"
	resultUnchanged = "unchanged"
)

// putSubscription adds the subscription of the path or replaces the
// whole of it, so that sending the same body again leaves the same
// subscription and an operator can hold a file of them beside the
// network. What it does not touch is what the running subscriber has:
// the registration state and its S-CSCF, the mark of an authentication
// under way, the IP-SM-GW of the user with the short messages waiting
// for it, and SQN_HE. The one exception is a new default public identity
// of a registered user, which deregisters the user
// (defaultIdentityChanged). The aka.sqn of the request is therefore read only
// where the subscription is new; replacing one never takes SQN_HE back,
// which would let an authentication vector be used twice.
//
// Everything else the request leaves out goes: a PUT with none of
// repository_data, mmtel_services and ut_password leaves the
// subscription with the MMTelServices document of the configuration, so
// what the user set over Ut is back to the configured default. The
// answer says which of created, updated and unchanged it did. With
// dry_run it changes nothing and answers the same, except that a
// creation it did not make answers 200 rather than 201.
//
// A replacement that changes the user profile of a registered user
// pushes the new profile to the S-CSCF before it answers
// (profileChanged, pushProfile), and one that changes the default public
// identity of a registered user deregisters the user instead
// (defaultIdentityChanged).
func (h *HSS) putSubscription(w http.ResponseWriter, r *http.Request, peers Peers) {
	impi := r.PathValue("impi")
	dry, err := dryRun(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	dec.DisallowUnknownFields()
	var req subscriptionRequest
	if err := dec.Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !strings.EqualFold(req.PrivateIdentity, impi) {
		http.Error(w, "private_identity: not the one of the path", http.StatusBadRequest)
		return
	}
	sub, err := req.subscription(h.config)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	want := sub.RepositoryData

	ctx := r.Context()
	// The lock is held over the read and the write, so that the request
	// replaces the subscription it has read and no Cx or Sh request of
	// the user is halfway through one of its own. A PPR goes without it,
	// so the way out that sends one lets it go first; the rest leave it
	// to the deferred call, which the once makes harmless either way.
	unlock, err := h.lockSubscriber(impi)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	unlock = sync.OnceFunc(unlock)
	defer unlock()
	stored, exists, err := h.store.Subscriber(ctx, impi)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	if dry {
		// The Store answers the 409 of a real request; a dry run asks it
		// the same question, so that it answers what the request would.
		taken, err := h.takenIdentity(ctx, sub)
		if err != nil {
			h.writeStoreFailure(w, err)
			return
		}
		if taken != "" {
			http.Error(w, fmt.Sprintf("%s: %s", ErrIdentityTaken, taken), http.StatusConflict)
			return
		}
	}

	if !exists {
		if !dry {
			if err := h.store.Add(ctx, sub); err != nil {
				h.writeAddFailure(w, err)
				return
			}
			h.log.Info("subscription added", "private_identity", sub.PrivateIdentity, "public_identities", sub.PublicIdentities)
		}
		status := http.StatusCreated
		if dry {
			status = http.StatusOK
		}
		h.writePutAnswer(w, status, resultCreated, Subscriber{Subscription: sub}, want)
		return
	}

	next := stored
	next.Subscription = sub
	if next.AKA != nil && stored.AKA != nil {
		next.AKA.SQN = stored.AKA.SQN
	}
	data, err := h.store.AllRepositoryData(ctx, impi)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	if sameSubscription(stored.Subscription, next.Subscription) && sameRepositoryData(data, want) {
		h.writePutAnswer(w, http.StatusOK, resultUnchanged, stored, data)
		return
	}
	// A dry run answers the deregistration too, as the PUT would leave the
	// user.
	reason, deregister := h.defaultIdentityChanged(stored, next)
	if deregister {
		// The RTR follows the write. The HSS deregisters the user first
		// (6.1.3.1), in the same write as the new subscription, so that a
		// store that fails in between leaves no user registered with a
		// default identity that the S-CSCF does not have.
		next.State, next.ServerName, next.SCSCF, next.AuthenticationPending = NotRegistered, "", diameter.Identity{}, false
	}
	if !dry {
		if err := h.store.Replace(ctx, next); err != nil {
			h.writeAddFailure(w, err)
			return
		}
		if deregister {
			// From here the RTR goes, whatever the rest of the request
			// meets: the HSS holds the user Not Registered, so the same PUT
			// sent again would find nothing to deregister. It goes once the
			// lock is let go, as a PPR does. The context outlives the client
			// (Provisioning), and the Answer timer of the peer bounds the
			// wait for the RTA.
			//
			// SIMPLIFIED: TS 29.228 6.1.2.1 and 6.1.3.1. The HSS does not
			// hold the SARs of the user back between this write and the
			// RTA. A re-registration whose SAR it answers in between has
			// the user Registered again, as 6.1.2.1 asks for a SAR of the
			// S-CSCF that served the user, and the RTR then ends that
			// registration at the S-CSCF: the HSS has the user Registered,
			// and the S-CSCF has no registration. With SERVER_CHANGE the UE
			// registers again at once, and that registration makes the two
			// agree. With PERMANENT_TERMINATION, every identity barred, the
			// UAR of the user is refused either way, and the HSS keeps the
			// state until a SAR of a terminating request, a PUT that gives
			// the set a default identity again, or a DELETE changes it.
			// Holding the lock over the RTR would close the window, but the
			// S-CSCF may be waiting for the answer to that very SAR before
			// it takes the RTR up.
			defer func() {
				unlock()
				h.log.Info("registration state", "private_identity", impi, "from", stored.State.String(), "to", NotRegistered.String(),
					"reason", "a new default public identity")
				if err := h.registrationTermination(ctx, peers, stored, reason); err != nil {
					h.log.Warn("RTR failed", "private_identity", impi, "scscf", stored.SCSCF.OriginHost, "error", err.Error())
				}
			}()
		}
		// The repository data follows the subscription. A store that fails
		// in between leaves the subscription written and its data not,
		// which the same PUT sent again finishes.
		ok, err := h.setRepositoryData(ctx, impi, data, want)
		if err != nil {
			h.writeStoreFailure(w, err)
			return
		}
		if !ok {
			http.Error(w, "no such subscription", http.StatusNotFound)
			return
		}
		h.log.Info("subscription replaced", "private_identity", sub.PrivateIdentity, "public_identities", sub.PublicIdentities,
			"state", stored.State.String())
		if !deregister && h.profileChanged(stored, next) {
			unlock()
			h.pushChangedProfile(ctx, peers, impi)
		}
	}
	h.writePutAnswer(w, http.StatusOK, resultUpdated, next, want)
}

// dryRun reads the dry_run of a request. Absent is false.
func dryRun(r *http.Request) (bool, error) {
	text := r.URL.Query().Get("dry_run")
	if text == "" {
		return false, nil
	}
	dry, err := strconv.ParseBool(text)
	if err != nil {
		return false, fmt.Errorf("dry_run: %q is not true or false", text)
	}
	return dry, nil
}

// takenIdentity is the public identity of sub that belongs to another
// subscription, or "". It looks each identity up by its key, so it costs
// the same however many subscriptions the HSS holds.
func (h *HSS) takenIdentity(ctx context.Context, sub Subscription) (string, error) {
	for _, id := range sub.PublicIdentities {
		owner, ok, err := h.store.SubscriberOf(ctx, id)
		if err != nil {
			return "", err
		}
		if ok && privateKey(owner.PrivateIdentity) != privateKey(sub.PrivateIdentity) {
			return id, nil
		}
	}
	return "", nil
}

// sameSubscription reports whether what a PUT would store is the stored
// subscription already. It compares the whole of a Subscription, so that
// a field added to one later is compared without this check changing,
// and leaves the repository data to sameRepositoryData: a stored
// subscription carries none in that field.
func sameSubscription(stored, next Subscription) bool {
	stored.RepositoryData, next.RepositoryData = nil, nil
	return reflect.DeepEqual(stored, next)
}

// sameRepositoryData reports whether the repository data that a PUT
// carries is what is stored: the same Service-Indications holding the
// same data. The sequence numbers are not compared, as they count the
// updates the data has had rather than saying what is in it (TS 29.328
// 6.1.2.1).
func sameRepositoryData(stored, want []sh.TransparentData) bool {
	if len(stored) != len(want) {
		return false
	}
	for _, d := range want {
		if s, ok := piece(stored, d.ServiceIndication); !ok || !sameData(s, d) {
			return false
		}
	}
	return true
}

// piece is the repository data of data under serviceIndication, and
// whether there is any. A Subscription holds each Service-Indication
// once (Subscription.Validate).
func piece(data []sh.TransparentData, serviceIndication string) (sh.TransparentData, bool) {
	i := slices.IndexFunc(data, func(d sh.TransparentData) bool { return d.ServiceIndication == serviceIndication })
	if i < 0 {
		return sh.TransparentData{}, false
	}
	return data[i], true
}

// sameData reports whether two pieces of repository data hold the same
// data, whatever sequence number either carries.
func sameData(a, b sh.TransparentData) bool {
	return a.ServiceData != nil && b.ServiceData != nil && bytes.Equal(a.ServiceData.XML, b.ServiceData.XML)
}

// setRepositoryData makes the repository data of the subscription the
// one that a PUT carries: every piece of want whose data is not stored
// already written, and every Service-Indication of stored that want
// does not name removed. A piece that is stored as it is goes
// unwritten, so that the sequence number of data nobody changed stays
// where an AS reading over Sh left it. It reports whether the
// subscription is still there.
func (h *HSS) setRepositoryData(ctx context.Context, privateID string, stored, want []sh.TransparentData) (bool, error) {
	for _, d := range want {
		if s, found := piece(stored, d.ServiceIndication); found && sameData(s, d) {
			continue
		}
		if ok, err := h.swapRepositoryData(ctx, privateID, d); err != nil || !ok {
			return ok, err
		}
	}
	for _, d := range stored {
		if _, found := piece(want, d.ServiceIndication); found {
			continue
		}
		// Data with no ServiceData is a removal (Store.
		// CompareAndSwapRepositoryData).
		if ok, err := h.swapRepositoryData(ctx, privateID, sh.TransparentData{ServiceIndication: d.ServiceIndication}); err != nil || !ok {
			return ok, err
		}
	}
	return true, nil
}

// swapAttempts bounds how often an update of the repository data, by
// the provisioning API or by a PUR, reads one piece of it again after
// another update got to it first. A request that has lost this many
// times is not winning the next one either, so the HSS answers it
// rather than trying for good, which a PUT of a subscription and a PUR
// would do with the subscriber's lock held; the sender sends it again.
const swapAttempts = 10

// swapRepositoryData stores one piece of repository data, or removes
// what is under its Service-Indication when it has no ServiceData. The
// piece goes in with the next sequence number, as an update over Sh
// would give it (TS 29.328 6.1.2.1), and with a compare and swap against
// what is stored, so that an update which the operator's tone or an Sh
// request made meanwhile is seen rather than overwritten. A swap that
// loses is read and tried again, up to swapAttempts times. It reports
// whether the subscription is still there: once it is gone, no swap can
// ever win.
func (h *HSS) swapRepositoryData(ctx context.Context, privateID string, data sh.TransparentData) (bool, error) {
	for range swapAttempts {
		stored, found, err := h.store.RepositoryData(ctx, privateID, data.ServiceIndication)
		if err != nil {
			return false, err
		}
		var old *sh.TransparentData
		if found {
			old = &stored
			data.SequenceNumber = sh.NextSequenceNumber(stored.SequenceNumber)
		} else if data.ServiceData == nil {
			return true, nil // nothing to remove
		}
		swapped, err := h.store.CompareAndSwapRepositoryData(ctx, privateID, old, data)
		if err != nil {
			return false, err
		}
		if swapped {
			return true, nil
		}
		if _, ok, err := h.store.Subscriber(ctx, privateID); err != nil || !ok {
			return false, err
		}
	}
	return false, fmt.Errorf("the repository data of %s under %s was changed by others %d times",
		privateID, data.ServiceIndication, swapAttempts)
}

// writePutAnswer answers a PUT with the subscription it leaves behind
// and the tone of the repository data that goes with it.
func (h *HSS) writePutAnswer(w http.ResponseWriter, status int, result string, sub Subscriber, data []sh.TransparentData) {
	resp := h.response(sub)
	resp.CustomizedAlertingTone = catOf(data)
	writeJSON(w, status, putAnswer{Result: result, Subscription: resp})
}

// catOf is the customized alerting tone of data, if it holds one.
func catOf(data []sh.TransparentData) *mmtel.CustomizedAlertingTone {
	for _, d := range data {
		if d.ServiceIndication != mmtel.CATServiceIndication || d.ServiceData == nil {
			continue
		}
		if t, err := mmtel.ParseCustomizedAlertingTone(d.ServiceData.XML); err == nil {
			return &t
		}
	}
	return nil
}

// subscriptionPatch is the body of a PATCH: the fields of a
// subscription it can change. Each is a pointer, so that a field the
// body leaves out stays as it is and a body of {} changes nothing.
type subscriptionPatch struct {
	TestUser       *bool   `json:"test_user"`
	ServiceProfile *string `json:"service_profile"`
}

// patchSubscription changes the mark and the service profile name of a
// subscription and nothing else. These two are what an operator can
// change at all without the credentials of the subscription: the HSS
// hands out neither the password nor the AKA keys (TS 29.228 Table
// 6.3.5 and Table 6.3.7), so changing the mark with a PUT would mean
// writing credentials the operator cannot read back.
//
// Neither field is an identity or a credential, so the request writes
// the subscriber back with Put rather than Replace: no public identity
// moves from one subscription to another, and Put keeps the credentials
// and SQN_HE that are stored.
//
// Both fields choose the service profile of the subscription, so a
// change that gives a registered user another profile pushes the new
// profile to the S-CSCF before the answer (pushProfile).
func (h *HSS) patchSubscription(w http.ResponseWriter, r *http.Request, peers Peers) {
	impi := r.PathValue("impi")
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	dec.DisallowUnknownFields()
	var patch subscriptionPatch
	if err := dec.Decode(&patch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if patch.ServiceProfile != nil {
		if err := h.config.CheckServiceProfile(*patch.ServiceProfile); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}

	ctx := r.Context()
	// The lock is held over the read and the write, so that the change
	// goes onto the subscriber the request has read and no Cx or Sh
	// request of the user is halfway through one of its own. It is let go
	// before a PPR, as in putSubscription.
	unlock, err := h.lockSubscriber(impi)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	unlock = sync.OnceFunc(unlock)
	defer unlock()
	stored, ok, err := h.store.Subscriber(ctx, impi)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	if !ok {
		http.Error(w, "no such subscription", http.StatusNotFound)
		return
	}
	s := stored
	if patch.TestUser != nil {
		s.TestUser = *patch.TestUser
	}
	if patch.ServiceProfile != nil {
		s.ServiceProfile = *patch.ServiceProfile
	}
	if err := h.store.Put(ctx, s); err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	h.log.Info("subscription changed", "private_identity", s.PrivateIdentity,
		"test_user", s.TestUser, "service_profile", s.ServiceProfile)
	if h.profileChanged(stored, s) {
		unlock()
		h.pushChangedProfile(ctx, peers, impi)
	}
	resp, err := h.responseWithCAT(ctx, s)
	if err != nil {
		h.writeStoreFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// writeAddFailure answers a request that would have given a public
// identity of one subscription to another.
func (h *HSS) writeAddFailure(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrIdentityTaken) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	h.writeStoreFailure(w, err)
}

// removeSubscription removes the subscription of privateID, and reports
// whether there was one. If its user was registered, the HSS then tells
// the S-CSCF (TS 29.228 6.1.3). The subscription is gone even when that
// fails: the HSS answers any later Cx request for the user as for an
// unknown one. When the store fails, no RTR goes: the HSS cannot tell
// whether the subscription is gone. A lock that is not taken leaves the
// subscription itself alone: another instance may be changing the
// subscriber.
func (h *HSS) removeSubscription(ctx context.Context, peers Peers, privateID string) (bool, error) {
	unlock, err := h.lockSubscriber(privateID)
	if err != nil {
		return false, err
	}
	s, ok, err := h.store.Delete(ctx, privateID)
	// The lock is not held over the RTR: the S-CSCF may be waiting on a
	// SAA for this user before it can take up the RTR.
	unlock()
	if err != nil || !ok {
		return false, err
	}
	log := h.log.With("private_identity", s.PrivateIdentity)
	log.Info("subscription removed", "state", s.State.String())
	if err := h.registrationTermination(ctx, peers, s, cx.PermanentTermination); err != nil {
		log.Warn("RTR failed", "scscf", s.SCSCF.OriginHost, "error", err.Error())
	}
	return true, nil
}

// Peers is how the HSS reaches a node that connected to it, by the
// Origin-Host of that node: an S-CSCF for a Registration-Termination-
// Request or a Push-Profile-Request, an SMS-IWMSC for an
// Alert-Service-Centre-Request, the DEA for the
// Alert-Service-Centre-Request to an SMS-IWMSC of another network, and
// an IP-SM-GW for the routing info query of an SMS-GMSC, which the HSS
// forwards (s6c.go). Hosts names the connected nodes of a realm that
// announced an application in their CER. *diameter.Server is one.
type Peers interface {
	Request(ctx context.Context, originHost string, request *diam.Message) (*diam.Message, error)
	Forward(ctx context.Context, originHost string, request *diam.Message) (*diam.Message, error)
	Hosts(realm string, application uint32) []string
}

// served reports whether an S-CSCF holds the user profile of u: u is
// Registered, or Unregistered, which is the state while an S-CSCF keeps
// the profile of a user who is not registered (TS 29.228 6.6.1). These
// are the states whose profile the HSS pushes, and whose S-CSCF it
// deregisters the user at, and u.SCSCF names the S-CSCF that either
// request goes to.
func served(u Subscriber) bool { return u.State != NotRegistered && u.SCSCF.OriginHost != "" }

// profileChanged reports whether a provisioning request that turned
// stored into next has to push the profile: an S-CSCF holds the user
// profile of this user, and the profile the HSS would now give it is
// another one. A request changes the profile by giving the subscription
// another service profile, by barring an identity or lifting a barring,
// by adding a public identity to the implicit registration set or taking
// one away (TS 29.228 6.5.2.1), or by a new MSISDN in the service
// information of a criterion.
//
// A PATCH changes neither the identities nor their barring, so the
// default public identity stays; a PUT that changes it deregisters the
// user instead of pushing (defaultIdentityChanged).
func (h *HSS) profileChanged(stored, next Subscriber) bool {
	if !served(stored) {
		return false
	}
	set := h.settings.Load()
	return !bytes.Equal(h.userProfileIn(set, stored).Marshal(), h.userProfileIn(set, next).Marshal())
}

// defaultIdentityChanged reports whether a provisioning request gives a
// registered user another default public identity: the first identity
// of the set that is not barred (TS 29.228 6.5.1.1), or none when the
// request bars them all. Moving another identity to the front of the
// set, barring the first one, lifting the barring of one before it, and
// taking the first one out of the set all do. TS 29.228 6.5.2.1 keeps
// such a change out of the PPR and has the HSS deregister the set with
// an RTR instead, so that no PPR changes the default identity that the
// S-CSCF holds (TS 24.229 5.4.1.8 NOTE 1).
//
// The reason is that of the RTR (6.1.3.1). While an identity is not
// barred, the subscription stays valid and the user has only to
// register again: SERVER_CHANGE asks the S-CSCF to have the user
// register again, which it does with the event deactivated (TS 24.229
// 5.4.1.5, 5.1.1.7). With every identity barred, registering again would
// not help, as the UAR is refused (TS 29.228 6.1.1.1 step 4):
// PERMANENT_TERMINATION says that no S-CSCF is to serve the user.
func (h *HSS) defaultIdentityChanged(stored, next Subscriber) (cx.ReasonCode, bool) {
	if stored.State != Registered || !served(stored) {
		return 0, false
	}
	set := h.settings.Load()
	before, after := h.userProfileIn(set, stored).DefaultIdentity(), h.userProfileIn(set, next).DefaultIdentity()
	// Another form of the same URI is the same identity.
	if before == after || ims.SamePublicIdentity(before, after) {
		return 0, false
	}
	if after == "" {
		return cx.PermanentTermination, true
	}
	return cx.ServerChange, true
}

// pushChangedProfile sends the PPR of a provisioning request that
// changed the profile, and logs the failure that the operator's request
// does not report: the subscription itself is written either way, and
// the S-CSCF gets the new profile at the next registration.
func (h *HSS) pushChangedProfile(ctx context.Context, peers Peers, privateID string) {
	if err := h.pushProfile(ctx, peers, privateID); err != nil {
		h.log.Warn("PPR failed", "private_identity", privateID, "error", err.Error())
	}
}

// pushProfile is the HSS initiated update of user information, TS 29.228
// 6.2.2: the S-CSCF that serves the user is given the whole user profile
// at once, rather than waiting for the next registration (6.6.1). The
// profile holds the public identities of the implicit registration set
// with their service profile, the unchanged ones included (6.5.2.1).
//
// The subscriber and the settings of the role are read here, so the PPR
// carries the profile of the moment it is sent rather than the one the
// provisioning request wrote, or the one of the settings that this
// instance read last; the pushes of one subscriber are serialised, so
// an older profile never lands at the S-CSCF after a newer one. A change made while a push of
// the subscriber is on its way waits for that push, up to pushLockWait,
// and then sends a PPR of its own.
//
// The lock held meanwhile is not the subscriber's own: the S-CSCF may
// have to answer a SAR of this user before it takes the PPR up, as it
// may for an RTR (removeSubscription), and that SAR needs the
// subscriber's lock.
//
// SIMPLIFIED: TS 29.228 6.5.2.3, 6.5.2.4 and 6.5.2.5. The PPR carries
// the user profile alone. The HSS stub keeps no charging addresses and
// no allowed WAF or WWSF identities to update, and it pushes no changed
// SIP Digest password: between two registrations the S-CSCF keeps no
// password of the user, so there would be nothing for SIP-Auth-Data-Item
// to replace.
//
// SIMPLIFIED: TS 29.228 6.2.2.1. A PPA that reports an error leaves the
// registration state as it is: the HSS neither sets a user the S-CSCF
// does not know to Not Registered nor deregisters the user with
// SERVER_CHANGE when the S-CSCF could not take the user information. The
// registration of a user is not ended for a push that failed; the
// S-CSCF reads the profile again at the next registration, and a user
// it does not know it asks the HSS for anew.
func (h *HSS) pushProfile(ctx context.Context, peers Peers, privateID string) error {
	return h.pushProfileUnder(ctx, peers, privateID, func(Subscriber) (*settings, error) { return h.settingsInForce(ctx) })
}

// pushProfileUnder is pushProfile with the settings that settingsFor
// gives the subscriber it has read, under the lock of its pushes; a nil
// one leaves the subscriber without a PPR.
func (h *HSS) pushProfileUnder(ctx context.Context, peers Peers, privateID string, settingsFor func(Subscriber) (*settings, error)) error {
	lockCtx, cancel := context.WithTimeout(ctx, pushLockWait)
	defer cancel()
	unlock, err := h.users.Lock(lockCtx, profilePushes(privateID))
	if err != nil {
		return err
	}
	defer unlock()
	u, ok, err := h.store.Subscriber(ctx, privateID)
	if err != nil || !ok || !served(u) {
		return err
	}
	set, err := settingsFor(u)
	if err != nil || set == nil {
		return err
	}
	ppr := cx.PushProfileRequest{
		Header:   diameter.NewHeader(h.node, u.SCSCF.OriginHost, u.SCSCF.OriginRealm),
		UserName: u.PrivateIdentity,
		UserData: h.userProfileIn(set, u).Marshal(),
	}
	answer, err := peers.Request(ctx, u.SCSCF.OriginHost, ppr.Message())
	if err != nil {
		return err
	}
	ppa, err := cx.ParsePushProfileAnswer(answer)
	if err != nil {
		return err
	}
	if !ppa.Result.Success() {
		return fmt.Errorf("PPA with %s", ppa.Result)
	}
	h.log.Info("pushed the user profile", "private_identity", u.PrivateIdentity, "scscf", u.SCSCF.OriginHost,
		"service_profile", set.serviceProfile(u.Subscription), "state", u.State.String())
	return nil
}

// pushLockWait is how long a push waits for the one of the same
// subscriber that is on its way. That one may wait up to 5 s for its PPA,
// which is more than lockWait, and a change that gave up before it ends
// would leave the S-CSCF with the profile before the change. It stays
// below ims.UserLockLease, after which the lock of a stopped instance is
// free anyway.
const pushLockWait = 8 * time.Second

// profilePushes is the name under which the pushes of one subscriber's
// profile are serialised. It is a lock of its own rather than the
// subscriber's, so that a Cx request of the user is still answered while
// a PPR is on its way. Both locks live in the same table, so the name
// carries a prefix; a private identity that carried the same prefix
// would only make the two locks wait for each other.
func profilePushes(privateID string) string { return "profile-push:" + privateID }

// registrationTermination is the network initiated de-registration by
// the HSS, TS 29.228 6.1.3, with reason: for a removed subscription,
// PERMANENT_TERMINATION tells the S-CSCF of a user that is Registered
// or Unregistered that no S-CSCF is to serve the user any more
// (6.1.3.1); for a new default public identity, the reason of
// defaultIdentityChanged. s is the subscriber as it was. The HSS has
// already forgotten the user or set it Not Registered, which has no
// S-CSCF name either way.
func (h *HSS) registrationTermination(ctx context.Context, peers Peers, s Subscriber, reason cx.ReasonCode) error {
	if !served(s) {
		return nil
	}
	rtr := cx.RegistrationTerminationRequest{
		Header:   diameter.NewHeader(h.node, s.SCSCF.OriginHost, s.SCSCF.OriginRealm),
		UserName: s.PrivateIdentity,
		// 6.1.3.1: when a private identity goes with all of its public
		// identities, no Public-Identity is sent.
		DeregistrationReason: cx.DeregistrationReason{ReasonCode: reason},
	}
	answer, err := peers.Request(ctx, s.SCSCF.OriginHost, rtr.Message())
	if err != nil {
		return err
	}
	rta, err := cx.ParseRegistrationTerminationAnswer(answer)
	if err != nil {
		return err
	}
	if !rta.Result.Success() {
		return fmt.Errorf("RTA with %s", rta.Result)
	}
	return nil
}

// writeStoreFailure answers a request whose subscription the HSS cannot
// read or write. It is not 404: the subscription may well be there.
func (h *HSS) writeStoreFailure(w http.ResponseWriter, err error) {
	h.log.Warn("subscriber store failed", "error", err.Error())
	http.Error(w, err.Error(), http.StatusInternalServerError)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
