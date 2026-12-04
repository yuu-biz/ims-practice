// Package oam is the OAM server: it operates every node of the network
// together through the maintenance API of each node (package
// maintenance).
// The oam role of cmd/ims runs it: it serves Handler under PathPrefix
// and the OAM screen (UIHandler) on the same listener.
//
// The OAM is the element manager of TS 32.101 and TS 32.102: the
// interface between it and the nodes is this project's own, as TS
// 32.600 4.2.1.3 leaves that interface to each product. It keeps no
// state of the nodes, and of the subscribers only the trace jobs that it
// makes: every other answer comes from the nodes when it is asked for.
//
// The nodes are an inventory that the configuration gives (Endpoint):
// a name, the roles and the URL of the maintenance listener. Several
// nodes may have the same role, so that a role can run as several
// instances. An operation on a role goes to
// every node of the role, at most Config.NodeConcurrency at a time and
// each within Config.NodeTimeout, and its answer (FanOut) has one entry
// for each node, with the node's answer or why it failed. A failed node
// is never left out, and the answer is 200 even when some nodes failed:
// the client reads succeeded and failed.
//
// Several OAM instances may run side by side. The handlers
// keep nothing between requests; what the OAM keeps is in its two
// stores, the configuration history (ChangeStore) and the backups
// (BackupStore), which the instances then share: the file stores of
// this package on one shared volume, or a shared database behind the
// same interfaces. The trace jobs are in a store of their own
// (TraceJobStore). Its files (FileTraceJobStore) serve one OAM instance
// alone, and several instances share internal/kvstore instead: two
// instances on one directory of those files could each make a job of
// one Trace Reference, or of one subscriber, and nothing stops a second
// one. A drain, a configuration change and a restore that
// two instances run at once are settled by the nodes and the HSS, which
// check the generation, the administrative state and each record. The
// subscriptions of the OSSs and the watches of the nodes for the alarm
// notifications are in a store too (NtfSubscriptionStore,
// AlarmWatchStore), which several instances share on internal/kvstore:
// each node is watched by one instance at a time, under a lease that the
// instances share out among them, and that an instance that cannot
// reach the node leaves to one that may (RunNotifications).
//
// The bodies are JSON, and every error is maintenance.ErrorBody,
// {"error": "..."}, as in the maintenance API. Times are RFC 3339.
// openapi.yaml, next to this file, describes each path with its bodies
// and answers in OpenAPI 3.1, and the tests check the handler against
// it.
//
//	GET  /oam/v1/inventory
//	     Inventory: the nodes of the configuration.
//	GET  /oam/v1/state
//	     FanOut of maintenance.NodeState for every node.
//	GET  /oam/v1/nodes/{node}/state
//	GET  /oam/v1/roles/{role}/state
//	     The same for one node, or for every node of a role.
//	PUT  /oam/v1/nodes/{node}/functions/{role}/administrative-state
//	PUT  /oam/v1/roles/{role}/administrative-state
//	     maintenance.AdministrativeStateRequest -> FanOut of
//	     maintenance.FunctionState. SHUTTINGDOWN starts the drain,
//	     UNLOCKED cancels it, LOCKED locks.
//	GET  /oam/v1/nodes/{node}/log-level
//	GET  /oam/v1/roles/{role}/log-level
//	     FanOut of maintenance.LogLevel.
//	PUT  /oam/v1/nodes/{node}/log-level
//	PUT  /oam/v1/roles/{role}/log-level
//	     maintenance.LogLevelRequest -> FanOut of
//	     maintenance.LogLevelChange. The level belongs to the node, so
//	     a node with several roles changes for all of them.
//	GET  /oam/v1/nodes/{node}/config
//	GET  /oam/v1/roles/{role}/config
//	     FanOut of maintenance.Configuration, secrets redacted.
//
// The alarms are the alarm lists of the nodes (TS 28.111 6.5),
// which the OAM reads when it is asked and keeps none of. The answer
// has an entry for every node, as a FanOut, and the records of all the
// nodes merged, the most severe first, then the newest first. A node
// that does not answer is a failed entry: the OAM makes up no alarm for
// it (Alarms). The filter goes to every node as it is.
//
//	GET  /oam/v1/alarms[?cleared=true|false][&min_severity=S]
//	     Alarms. The filter is that of the maintenance API; a bad one
//	     is 400 before any node is asked.
//	PUT  /oam/v1/nodes/{node}/alarms/{id}/ack-state
//	     AckStateRequest -> FanOut of maintenance.AlarmRecord:
//	     acknowledges an alarm of the node, or takes the
//	     acknowledgement back, for the operator of the request and with
//	     the name of the OAM as the system. A request that the node
//	     would refuse, such as one without an operator, with one of
//	     white space alone or with one longer than the node takes, is
//	     400 before the node is asked. An id that the node does not
//	     have is the node's 404 in the entry.
//
// The same alarms are offered to an OSS by the 3GPP management
// services (package mns), when the configuration names a SubNetwork
// and an {MnSRoot} (Config.SubNetwork, Config.MnSRoot). The OAM is the
// MnS producer and the OSS the MnS consumer (TS 28.533). The SubNetwork
// has one AlarmList (TS 28.111 V20.0.0 7.3.2), with the records of every
// node, which the OSS reads and acknowledges with the generic
// provisioning operations of TS 28.532 V20.2.0 over the REST rules of
// TS 32.158 V20.1.0. The paths and the bodies are those of
// TS28532_ProvMnS.yaml 19.2.0 and TS28111_FaultNrm.yaml 19.3.0, which
// package mns names; MnSHandler serves them under MnSPathPrefix, such
// as /3GPPManagement/ProvMnS/v19/:
//
//	GET    {MnSRoot}/ProvMnS/v19/SubNetwork={sn}/AlarmList=1[?filter=F][&dataNodeSelector=F][&fields=L][&scope=S]
//	       getMOIAttributes (TS 28.532 11.1.1.2): the AlarmList-Single
//	       Resource, its records keyed by <node>.<alarm_id> and its
//	       objectInstance below SubNetwork={sn},ManagedElement=<node>.
//	       A node that does not answer is the unreliableAlarmScope
//	       (TS 28.111 6.11), and its records are left out (AlarmList).
//	PATCH  {MnSRoot}/ProvMnS/v19/SubNetwork={sn}/AlarmList=1
//	       modifyMOIAttributes (11.1.1.3) with a JSON Merge Patch
//	       (application/merge-patch+json) of the ackState, ackUserId and
//	       ackSystemId of records of one node -> 204.
//	PUT    the same path: 403, the list cannot be replaced.
//	DELETE the same path: 403, the list cannot be deleted.
//	PUT    {MnSRoot}/ProvMnS/v19/SubNetwork={sn}/NtfSubscriptionControl={id}
//	       createMOI (11.1.1.1): the NtfSubscriptionControl-Single
//	       Resource of a subscription to the alarm notifications (TS
//	       28.622 V20.4.0 4.3.22) -> 201 with Location for a new one, 200
//	       for one that it replaces.
//	GET    the same path: getMOIAttributes, the Resource.
//	DELETE the same path: deleteMOI (11.1.1.4), which ends the
//	       subscription -> 204.
//
// The errors have the bodies of TS 32.158 6.6.3, and the type and
// reason of 6.6.4 and 6.6.5. A query of a GET is checked before any
// node is asked: an unknown name is 400 with QUERY_PARAM_NAMES_INVALID,
// a value that cannot be read 400 with QUERY_PARAM_VALUES_INVALID, and
// one that asks for more than the OAM evaluates 500 with
// QUERY_PARAMS_TOO_COMPLEX. A patch is checked whole before any node is
// asked; its answers are listed at patchAlarmList. The body of a PUT of
// a subscription that does not validate against its schema is 400 with
// NEW_OBJECT_REPRESENTATION_INVALID (putNtfSubscription): a name that
// the schema does not have, or one that differs from it in case alone,
// a name given twice, a null where the schema allows none, or a part of
// another form. A subscription with a HeartbeatControl, an object
// that a consumer cannot create here, is 403 with
// OBJECT_CREATION_NOT_ALLOWED, and one with another part of its schema
// that the OAM does not take, such as VsDataContainer, 500 with
// SERVER_LIMITATION (checkNtfSubscription). The subscriptions are in
// their own store (Config.NtfSubscriptions), which several instances
// share, at most Config.MaxNtfSubscriptions of them: their number
// follows the number of OSSs.
//
// The notifications go to the notificationRecipientAddress of each
// subscription that selects them, as a POST of the bodies of
// TS28111_FaultNotifications.yaml 19.3.0, which the OSS answers with 204
// (TS 32.158 5.5.4). Any other answer, a redirect too, which the OAM
// does not follow, is a notification that the OSS did not take.
// RunNotifications watches each node: it reads the journal of the
// changes of the node's alarm list (maintenance.AlarmEvents), and sends
// notifyNewAlarm, notifyChangedAlarmGeneral, notifyClearedAlarm and
// notifyAckStateChanged for its events, in their order.
// notifyPotentialFaultyAlarmList says that a node stopped answering,
// and notifyAlarmListRebuilt with ALIGNMENT_REQUIRED that it came back,
// that it started again, that events left its journal before they were
// sent, or that its full list dropped a record. How far the
// notifications of each node have been sent is in a store
// (Config.AlarmWatches), so that the instance that watches the node
// next goes on from there. A recipient that does not take a
// notification is not sent it again, nor any other until it has taken
// a notifyAlarmListRebuilt of the whole list, which is tried once every
// Config.MissedRetryInterval.
//
// Of the ProvMnS
// operations, createMOI and deleteMOI of other objects, the reading of
// the SubNetwork and its ManagedElements, and scopes that reach below
// the base object are not served: the nodes are no managed objects of an
// NRM, and fault supervision needs only the alarm list.
//
// A configuration change goes to one node or every node of a role, all
// with one new generation above the highest that they have, so that
// the nodes of a role keep one generation, and the OAM records what each
// node changed in its history (Config.History): the operator, the time
// and
// the value of each setting before and after. A rollback puts the
// previous values back as a new change with a new generation, so the
// history keeps both (TS 32.600 7.1 d). It is refused with 409, naming
// each setting, when a later change of the same node touched one of the
// settings, or when the node no longer has the value that the change
// set, unless the request forces it. A node that has the previous value
// already, as an instance of a role whose instances share their
// settings has once the rollback reached another of them, is rolled
// back for that setting.
//
//	PATCH /oam/v1/nodes/{node}/config
//	PATCH /oam/v1/roles/{role}/config
//	      maintenance.ConfigurationChangeRequest without a generation ->
//	      FanOut of ChangeRecord.
//	GET   /oam/v1/nodes/{node}/config/history[?limit=n]
//	      History of the node, the newest first.
//	GET   /oam/v1/config/history/{id}
//	      ChangeRecord.
//	POST  /oam/v1/config/history/{id}/rollback
//	      RollbackRequest (or no body) -> ChangeRecord of the rollback.
//	POST  /oam/v1/config/change-sets/{id}/rollback
//	      RollbackRequest (or no body) -> FanOut of ChangeRecord: each
//	      record of one change of a role, rolled back.
//
// Subscriptions go to the HSS provisioning API
// (Config.HSSProvisioning), which the OAM calls as a client; the OAM
// keeps none. A bulk provisioning is a stream of SubscriptionRecord,
// one JSON object per line, and its answer a stream of StreamLine
// (application/x-ndjson): the outcome of each record, in the order of
// the lines, then the summary. The OAM reads, sends and reports a
// record at a time, at most Config.ProvisioningConcurrency at once, so
// a file of any length takes bounded memory. Each outcome is created,
// updated, unchanged, deleted, rejected (the record is wrong; the reason
// says why) or failed (the HSS did not take it; sending it again may
// succeed). Sending the same file again changes nothing: every record is
// unchanged. A dry run asks the HSS what it would do and changes
// nothing. The records reach the HSS in no set order, so a file names
// each subscription once.
//
//	POST   /oam/v1/provisioning[?dry_run=true]
//	       stream of SubscriptionRecord -> stream of StreamLine.
//	GET    /oam/v1/subscriptions/{impi}
//	       Subscription, as the HSS shows it, without credentials.
//	PUT    /oam/v1/subscriptions/{impi}[?dry_run=true]
//	       SubscriptionRecord -> Outcome: 201 created, 200 updated or
//	       unchanged.
//	DELETE /oam/v1/subscriptions/{impi}[?dry_run=true]
//	       Outcome: 200 deleted, 404 when there is none.
//	PUT    /oam/v1/subscriptions/{impi}/customized-alerting-tone
//	       AlertingToneRequest -> AlertingTone: the tone that the
//	       callers of the user hear while it rings (CAT, TS 24.182
//	       4.5.2), which the operator provisions and the user has no
//	       standard way to set (4.8). The rest of the subscription
//	       stays as it is.
//
// Every identity of a record must be test data, so that no real
// subscriber's data enters the network: a number is
// a test IMSI of PLMN 001/01 or a fictional NANP number of 555-0100 to
// 555-0199. The credentials of a record (password, ut_password, aka.k,
// aka.opc) go to the HSS and nowhere else: a report, an error or a log
// line never shows them, even when the HSS quotes them in a refusal.
//
// Test users are an attribute of the subscription in the HSS,
// and the HSS gives each subscription a service profile: the one named
// on it, else the test users' one for a test user, else the default
// one. A feature is enabled for test users only by making a profile
// that has it the test users' one, a configuration change of every HSS
// node, in the history like any other. Admitting test users only is the
// HSS setting hss.admission. The answer to "is this feature active for
// this subscriber" comes from the subscription and the configuration of
// an HSS node, never from a walk over the subscribers.
//
//	GET  /oam/v1/test-users
//	     TestUsers: the admission, the two profiles, the features of
//	     each profile.
//	PUT  /oam/v1/test-users/service-profile
//	     ServiceProfileRequest -> FanOut of ChangeRecord.
//	PUT  /oam/v1/test-users/admission
//	     AdmissionRequest -> FanOut of ChangeRecord.
//	PUT  /oam/v1/subscriptions/{impi}/test-user
//	     TestUserRequest -> Subscription.
//	GET  /oam/v1/subscriptions/{impi}/features/{feature}
//	     FeatureState, with the reason when it is not active.
//
// A backup holds the persistent data of the network, section by
// section (Section): the HSS subscriptions, credentials and SQN_HE
// included, through a paged export of the HSS provisioning API. It is
// one archive of JSON lines in the BackupStore, with a manifest that
// records each step. A restore checks the archive whole first, then
// either says what each record would do (a dry run, the diff) or puts
// each back through the same PUT as a provisioning. Restoring twice
// changes nothing the second time. A restored subscription is Not
// Registered, and its SQN_HE is the one of the backup. Registrations,
// dialogs and other state that lives only while a node runs are not
// backed up: the UEs and the restoration procedures rebuild them.
//
//	POST   /oam/v1/backups
//	       BackupRequest (or no body) -> stream of StreamLine: each
//	       step, then the Manifest.
//	GET    /oam/v1/backups
//	       Backups, the newest first.
//	GET    /oam/v1/backups/{id}
//	       Manifest, with each restore from it.
//	POST   /oam/v1/backups/{id}/restore[?dry_run=true]
//	       RestoreRequest (or no body) -> stream of StreamLine: the
//	       steps, an outcome per record, then the Summary. 409 for a
//	       backup that did not complete.
//
// A trace job is the management based activation of TS 32.422 4.1.1.5:
// the OAM activates a Trace Session for one subscriber on every S-CSCF
// and P-CSCF of the inventory, which record the signalling of the
// subscriber and send it to the TCE in files of TS 32.423
// (internal/trace, internal/tce). This API is this project's own, not
// one of 3GPP: its attributes have the names of the TraceJob,
// TraceConfig and TraceTarget of TS 28.622 4.3.30, 4.3.57 and 4.3.76,
// and it claims no conformance to TS 28.623. Making a job activates it,
// and its attributes never change. A deactivated job stays, so that its
// files can still be read. The OAM puts in what the consumer that asks
// for a Trace Session puts in in TS 28.622 4.3.30.1: the Trace
// Reference, of the PLMN of the OAM (Config.PLMN) and a Trace ID that
// it chooses, and the address of the TCE (Config.TCE). A job traces one
// public user identity, which must be test data as the identities of a
// subscription are, and a subscriber has one job until every node has
// deactivated it. The job keeps what each node answered, and a node
// that failed is sent the same request again by the resend. A node that
// the inventory no longer has with its role is sent nothing: its
// activation fails, and its deactivation counts as done, so that a node
// that the operator took out of the inventory does not hold the
// subscriber for good; a node of the inventory that does not answer
// holds it until it answers. Activating and deactivating a job is no
// configuration change of a node, and the history does not record it.
// Like the rest of the API, the trace jobs ask for no authentication
// (the SIMPLIFIED below): any client that reaches the listener may
// trace a test subscriber.
//
//	POST /oam/v1/trace-jobs
//	     TraceJobRequest -> 201 TraceJob: the job, with what each node
//	     answered to its activation.
//	GET  /oam/v1/trace-jobs[?after=R][&limit=n]
//	     TraceJobList: a page of the jobs in the order of their Trace
//	     References, at most n of them (1000 without a limit), after R.
//	GET  /oam/v1/trace-jobs/{traceReference}
//	     TraceJob.
//	POST /oam/v1/trace-jobs/{traceReference}/deactivate
//	     TraceJobAction (or no body) -> TraceJob: deactivates the job,
//	     and sends the deactivation to every node of the job that has
//	     not answered one with success.
//	POST /oam/v1/trace-jobs/{traceReference}/resend
//	     TraceJobAction (or no body) -> TraceJob: sends the activation
//	     of an active job, or the deactivation of a deactivated one, to
//	     each node that has not answered it with success.
//	DELETE /oam/v1/trace-jobs/{traceReference}
//	     -> 204: removes the files of the job from the TCE, then the
//	     job. 409 for a job that is active, or that a node has not
//	     deactivated yet.
//
// The nodes send the files of a job to the TCE, and the OAM reads them
// there (Config.TCE), as the browser of the screen of the OAM does not
// reach the TCE. The answers are those of the API of the TCE
// (internal/tce): 404 for a job that does not exist or a file that the
// TCE does not hold, 400 for a file name that the TCE does not take,
// 502 when the TCE does not answer or fails.
//
//	GET  /oam/v1/trace-jobs/{traceReference}/files
//	     tce.FileList: the files of the job, the earliest first; empty
//	     before a node has sent one.
//	GET  /oam/v1/trace-jobs/{traceReference}/files/{fileName}
//	     The file as the TCE received it, application/xml.
//	GET  /oam/v1/trace-jobs/{traceReference}/files/{fileName}/messages
//	     tce.MessageList: the messages of the file, each with its SIP
//	     text.
//
// Status codes: 400 for a body that does not parse, has an unknown
// field or a value out of range, or a path whose Trace Reference is not
// 12 upper-case hex digits; 404 for a node, role, subscription, record,
// backup, feature or trace job that does not exist, or an unknown path;
// 405 with Allow for a method that a path does not take; 409 for a
// record that the HSS refuses because one of its identities belongs to
// another subscription, a rollback in conflict (with
// ErrorBody.settings), a restore of a backup that did not complete, or a
// trace job of a subscriber that another job traces or another request
// claims at the same moment, or that another request removed while it
// was made, or the removal of a job that is not
// deactivated on every node; 502 when the HSS, a node
// or the TCE does not answer or fails, or the name of the TCE does not
// resolve; 503 when the OAM has no HSS provisioning API, history, backup
// store or HSS node, or no store of trace jobs, PLMN or TCE.
//
// SIMPLIFIED: TS 32.600 4.2.1.1. Only operators with the right
// authorisation may change the configuration of the network. The OAM
// API has no authentication and no authorisation, and runs over
// cleartext HTTP like every interface here, so that a capture shows
// the requests, as the maintenance
// API does. It relies on the OAM listener being reachable from the
// internal network only, never published on the host or to the
// internet; operator in a request is what the caller says, not a
// checked identity. The same holds for the 3GPP management services
// (MnSHandler): any client that reaches the listener reads and
// acknowledges the alarms, and creates a subscription with any http or
// https notificationRecipientAddress, to which the OAM then posts the
// alarm notifications.
package oam
