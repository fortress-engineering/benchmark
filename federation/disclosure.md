# Evidence requests, retention and disclosure

Service disclosure. Capture certified statutory records. Maintain legal hold,
retention, paired release authority and recipient access. Policy expressed as
business obligations for this simulated exchange. No real personal data.

## Vault

* advance Day — strictly later (stale), valid date. Initial 1.
* collection ID Site Actor Day — new vault, retention 1..3650 days.
  Read charter.unit ID=Site, require active. Actor custodian. Starts open.
* lock ID / unlock ID — open / locked. Stops capture and new requests only.
* capture ID Ref Key — new document for open vault Ref, no prior capture of
  filing Key in any vault (duplicate). Read filing.filing ID=Key. Status
  accepted or superseded (waiting). Freeze sender, period and protocol.
  Enter indexed.
* fetch ID — indexed. Read filing.payload ID=filing. Require header of
  six fields, matching protocol and sender, period, positive count and
  matching number of segments (otherwise corrupt). Freeze exact payload.
  Enter stored. Retain through today + vault retention inclusive.
* document ID — row Vault:Filing:Sender:Period:Protocol:Status:Until:Holds.
  Until zero before storage, Holds counts current legal holds.
* hold ID Ref Actor — new legal hold on stored document Ref, Actor
  distinct from custodian (separation). State active.
* release ID Actor — active hold, original holder (denied), state released.
* restriction ID — hold row Document:Holder:Status.
* extend ID Day — stored document, valid date strictly later than current
  expiry (stale after range). Extend until Day.

## Controlled review

* request ID Ref Actor Kind Day Units — new request for stored document
  Ref in open vault. Actor recipient distinct from custodian (separation).
  Kind full or summary. Expiry Day valid today through document Until,
  Units view count 1..10 (invalid). State requested.
* reject ID Actor — requested. Vault custodian (denied). State rejected.
* review ID Actor — requested, vault custodian only (denied), unexpired
  (expired). State reviewed.
* sign ID Actor Ref — reviewed, unexpired (expired), Actor distinct from
  recipient and custodian (separation). Call charter.sign ID Actor Ref
  Site=vault unit Key=disclosure Kind=audit Amount=view count. Enter active.
* revoke ID Actor — active, vault custodian (denied), state revoked.
* expire ID — requested, reviewed or active. Today after expiry (early).
  Enter expired.
* access ID — request row Document:Recipient:Kind:Expiry:Views:Used:Status.
* view ID Ref Actor — new access ticket for active request Ref. Actor
  recipient (denied), unexpired (expired). Increment used, enter spent
  on last ticket. Ticket issued today. Ticket ID prevents duplicate use.
* read ID Actor — existing ticket. Actor recipient (denied), today equals
  issue day (expired), request active or spent (conflict). Full returns ID
  row frozen payload. Summary returns map by schedule Kind of
  Count:SumA:SumB recomputed from stored payload. No extra use on read.
* audit ID — document, map tickets issued for this document to
  Request:Recipient:Kind:Day.

## Disposal

* nominate ID Actor — stored document, vault custodian (denied),
  today strictly beyond retention (early), no active holds (held), no
  requested, reviewed or active requests even if expired by date (pending).
  Enter retiring. No new requests or holds from this point.
* rescue ID Actor — retiring. Actor independent of custodian (separation).
  Restore stored status. No automatic extension.
* erase ID Actor — retiring. Actor independent of custodian (separation).
  Erase the document's stored payload in this vault only. Preserve document
  metadata and ticket history. Enter erased. No entitlement to read from
  upstream, no purge of independent public filings.
* inventory ID — vault row Unit:Custodian:Retention:Status:Stored:Erased.
  Stored counts documents with payload including retiring.
