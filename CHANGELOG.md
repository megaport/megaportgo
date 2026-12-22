# Unreleased

## New Features
- Add `SolutionUID`, `SolutionType` and `SolutionName` to `Port` and `VXC`, so `GetPort`, `GetVXC` and the list calls return the Solution, such as a DCI, that the product belongs to. The API leaves them out for a product in no Solution, and they are then empty. The API reports a Solution whether it is active or not.
- Add `MetroID` and `Storage` to `LocationV3`: the ID of the location's metro, and the object, block and file storage tiers sold there, as `StorageTier` values. `Tiers` is empty when the location does not sell that storage type.
- Add `None` to `LocationV3DiversityZones` for the `none` diversity zone that `GET /v3/locations` returns: capacity with no red or blue zone. Some locations sell Ports only there. The `LocationV3` helpers (`GetMegaportSpeeds`, `GetMCRSpeeds`, `HasMCRSupport`, `HasMVESupport`, `GetMVEMaxCpuCores`, `GetNATGatewaySpeeds`, `HasNATGatewaySupport`, `SupportsNATGatewaySpeed`) and `IsOrderable` now count it, so they can report capacity that is not in the red or blue zone. `none` appears only in responses; to order on it, leave the diversity zone empty.
- Add `RateLimit` to `BuyDCIRequest`, the speed of the DCI: the rate limit of its VXC. `PortSpeed` is now the speed of the Ports only, so a DCI can ride on Ports that are larger than its speed, such as a 25000 Mbps DCI on 100000 Mbps Ports. A zero `RateLimit` takes `PortSpeed`, which keeps the earlier behavior.
- Add `SolutionService.GetSolutionCancellationCharges`, which gets the early termination fee that a cancel of a Solution would charge now, with `GET /v1/solutions/{uid}/cancellation_charges`. It does not cancel the Solution. The amounts are nil for a company without pricing visibility. Code that implements `SolutionService`, such as a mock, needs the new method.
- Add `SolutionService.ListSolutions`, which lists the caller's company's Solutions as `SolutionSummary` values with `GET /v1/solutions`. It lists active Solutions only; set `ListSolutionsRequest.IncludeInactive` to include cancelled ones. A summary has no locations, speed or provisioning status; read those with `GetSolution`. Add `SolutionService.LockSolution` and `UnlockSolution`, which lock and unlock a Solution with `POST` and `DELETE /v1/solutions/{uid}/lock`. The API refuses to update or cancel a locked Solution. Code that implements `SolutionService`, such as a mock, needs the new methods.
- Add `Price` (`*SolutionPrice`) to `SolutionBillable` so `GetSolutionBillable` returns the Solution's currency and monthly rate, with and without discounts. `Price` is nil when the API cannot work out the price, and the rates are nil for a company without pricing visibility.
- Add `IPAddressService` for ordering standalone IP Address blocks: `CreateIPAddress`, `ValidateIPAddressOrder` and `BuyIPAddress` to order and purchase a block, `GetIPAddress`, `ListIPAddresses`, `UpdateIPAddress` and `DeleteIPAddress` to manage it, and `LinkIPAddressVxc`, `UnlinkIPAddressVxc` and `ListIPAddressVxcLinks` for its transit VXC links.
- Add `SolutionService.CancelSolution`, which cancels a Solution and every member service now with `POST /v1/solutions/{uid}/cancel`. Add the `SolutionCancellationReason` constants for its optional reason. Code that implements `SolutionService`, such as a mock, needs the new method.
- Add `CostCentre`, `ReverseDNS` and `Shutdown` to `IX` so `GetIX` returns the cost centre, reverse DNS and shutdown state the API already sends.
- Add `SolutionService.UpdateSolution`, which changes a Solution's name and service level reference with `PUT /v1/solutions/{uid}`. An empty `ServiceLevelReference` clears it. Code that implements `SolutionService`, such as a mock, needs the new method.
- Add `SolutionService` for ordering DCI Solutions. `BuyDCI` orders a Port at each end and the VXC between them as one item. `GetSolution` reads a Solution and its member services, and `GetSolutionBillable` reads its term and auto-renew setting. The API accepts a DCI term of 12, 24 or 36 months.
- Add `CompanyService` with `GetCurrentCompany`, which returns the company the caller acts in (UID, name, account type and any parent company) from `GET /v2/me`. Session users also get `CompanyID`, `RootAccountType`, `IsManagedContext` and `Companies`. Add the `AccountType` type and constants.
- Add `ProductAvailabilityService` with `ListCompanyProductAvailability`, which lists the products a company can order and the markets each is available in.
- Add `AggregationID` to `BuyPortRequest` so a port order can add ports to an existing LAG. Set it with `LagCount` to say how many ports to add, and send the LAG's own `LocationId` and `PortSpeed`. Leaving it zero keeps today's behavior.
- Add `InterfaceType`, `IpSecTunnelOptions`, `Description`, `IpMtu`, `VLAN`, `PacketFilterIn`, `PacketFilterOut` and `DhcpPools` to `CSPConnectionVirtualRouterInterface` so `GetVXC` returns the settings the API already stores on an MCR interface, including IPsec tunnel configuration. A setting the API omits decodes as nil, not zero. A read fills in `InterfaceType` with `InterfaceTypeSubInterface` when the API omits it, which it does on every plain subinterface. `IpSecTunnelOptions` uses the new read-only `IPsecTunnelState` type, which deliberately omits the pre-shared key. The API returns the key in plaintext on this path, and decoding it would carry a live secret into Terraform state and CLI output.
- Add `DhcpPools` to `PartnerConfigInterface` so a VXC order or update can serve a DHCP pool on an MCR interface. The API accepts at most one pool per interface.
- Add `WithCallContext` client option that sets the `X-Call-Context` header so API calls act on behalf of a managed account (identified by company UID).
- Add `AsOverride` (`*bool`) to `BgpConnectionConfig` so consumers can enable AS Override for eBGP peering. Unset leaves the API default in place.
- Add `MCRService.GetMCRIPsec` to read an MCR's IPsec tunnels and tunnel counts. This endpoint does not return the pre-shared key or the phase lifetimes.
- Add the `OrderApprovalType` constants `OrderApprovalTypeEarlyTermination`, `OrderApprovalTypeAddOn`, `OrderApprovalTypeIPAddressPartnerOrder` and `OrderApprovalTypeIPAddressCompliance`. A cancel approval has the type `EARLY_TERMINATION`.
- Add `ListOrderApprovalsRequest.Type`, `OrderApproval.CompletedAt` and `OrderApproval.CreatedBy`. `Time` also decodes an RFC 3339 string.
- Add `ActivityNames`, `From`, `To`, `PageSize`, `Sort` and `Direction` to `GetUserActivityRequest` to filter and sort the entries `GetUserActivity` returns.

## Changes
- Breaking: `OrderApprovalActionRequest.Comments` is renamed to `Comment`, to match the API. `ApproveOrderApproval`, `RejectOrderApproval` and `WithdrawOrderApproval` now send the comment as `comment`, which is the key the API reads. They sent `comments`, so the API saw a blank comment and `RejectOrderApproval` failed with a 400.
- Breaking: `IPAddressService.ValidateIPAddressOrder` returns only an `error`, not a result. The validate endpoint returns an empty data list for this product, which the method used to treat as an error, so it failed for every block. It now reports a validation failure from the API, or nil when the design is valid. The `IPAddressValidateResult` and `IPAddressOrderPrice` types are removed. Code that implements `IPAddressService`, such as a mock, needs the updated method signature.
- Breaking: `IXUpdate.CostCentre` is now a `*string`. `UpdateIX` sends an empty `UpdateIXRequest.CostCentre`, which clears the cost centre. Before this change, `UpdateIX` dropped an empty value from the request. A nil `CostCentre` leaves the cost centre unchanged.
- Breaking: `CostCentre` on `ModifyPortRequest`, `ModifyMCRRequest`, `ModifyMVERequest` and `ModifyProductRequest` is now a `*string`. A nil `CostCentre` leaves the cost centre unchanged. Before this change, `ModifyPort`, `ModifyMCR` and `ModifyMVE` sent an empty cost centre when the caller left it unset, so a rename on its own cleared it. A pointer to an empty string still clears it.
- Breaking: `GetUserActivity` calls `GET /v4/activity`, because the API is removing `GET /v3/activity` on 8 January 2027. It returns the caller's own entries, 10 by default, and ignores `PersonIdOrUid` and `CompanyIdOrUid`, which are deprecated. Actions made with an API key are not included. `UserActivity` marshals `CreateDate` as `createdAt`. The method used to fail on every call, because v3 wraps the list in `data`.
- `New`, `NewClient` and `DoRequest` use an HTTP client with a 5 minute timeout when the caller passes no `http.Client`. Before this change they used `http.DefaultClient`, which has no timeout, so a server that never replied blocked the call until the context ended.
- Breaking: `ListOrderApprovals` calls `GET /v4/order_approvals`, because the API is removing `GET /v3/order_approvals`. `Direction` now changes the sort order, which it did not on v3. `Sort` takes `createdAt`, `serviceId`, `status` or `type`. The SDK sends v3's `createDate` as `createdAt`, and the API returns 400 for other v3 sort fields such as `completionDate`. A `Sort` with no `Direction` sorts ascending.
- Breaking: `ListOrderApprovals` returns page 1 for a `PageNumber` past the last page, where v3 returned an empty page. An empty result has `TotalPages` 0, not 1. A caller that is not a partner, Megaport staff or a managed account gets 403, where v3 returned 401.
- Breaking: `OrderApproval` marshals `AcctName`, `AcctRef` and `CreateDate` as `accountName`, `accountReference` and `createdAt`. `OrderApproval.CreateDate` now keeps its milliseconds and the UTC zone the API sends. `OrderApproval.Detail` no longer contains `type`. Read `OrderApproval.Type` instead. `ListOrderApprovalsAPIResponse` is deprecated.
- `ListNATGatewayIPRoutes`, `ListNATGatewayBGPRoutes` and `ListNATGatewayBGPNeighborRoutes` keep polling when the API answers HTTP 202 for an operation that is still running. Before this change, the first 202 returned an empty route list. `GetNATGatewayDiagnosticsRoutes` returns the new `ErrNATGatewayDiagnosticsNotReady` on a 202.
- `CreateUser` and `UpdateUser` send the phone as given and leave the format check to the API. They used to reject a phone that failed the SDK's own pattern before sending the request. The API still validates the format, so use E.164, for example `+14155552671`.
- `GetProductType` accepts a 206 Partial Content response. `GET /v2/product/{productUid}` returns a 206 for any product whose service details the API cannot load, such as an AWS Interconnect. The method used to reject a 206 with an error.
- `ListNATGatewayIPRoutes`, `ListNATGatewayBGPRoutes` and `ListNATGatewayBGPNeighborRoutes` keep polling while the API reports the operation as still running (HTTP 400 `The polling result for async mode is not ready yet`). They used to fail on the first poll for any operation slower than 2s. A 200 with an empty route list now returns at once. A poll timeout mid-request returns `ErrNATGatewayDiagnosticsTimeout`, and every other error returns unchanged. The timeout error now names the operation ID.
- `CreateNATGateway` and `UpdateNATGateway` leave `diversityZone` out of the request when `NATGatewayNetworkConfig.DiversityZone` is empty. A create with no zone used to fail with a 400 "Malformed request body". The API now picks the zone on a create and keeps the current zone on an update.
- `ModifyProduct` and `UpdateIX` return `ErrModifyPendingApproval` when the API creates an order approval request instead of applying the change. That case used to read as a successful update, though the API applied no field in the request. `ModifyPort`, `ModifyMCR`, `ModifyMVE` and `UpdateIX` return it without waiting.
- `DeleteProduct` returns `ErrCancelPendingApproval` when the API creates an order approval request instead of canceling. That case used to read as a successful cancel on a product that was still live. Every product delete method forwards it.
- `UpdateMCRWithAddOn` returns `ErrModifyPendingApproval` without waiting when the API creates an order approval request instead of adding the add-on. That case used to read as a successful add-on order, though the API added nothing.
- `CSPConnectionOraclePort.FirstVXCServiceID` is deprecated. Use `VXCServiceIDs[0]`. A read fills it from `VXCServiceIDs` when the API leaves out `firstVxcServiceId`, which it stops sending in an upcoming release.
- Add `Prefixes` to `CSPConnectionAWS` so an AWS VXC read returns the prefixes the API reports. The value decodes from either a JSON string or an array of strings, joined with commas.
- Bump Go toolchain to 1.26.5 to pick up a `crypto/tls` fix for an Encrypted Client Hello privacy leak ([GO-2026-5856](https://pkg.go.dev/vuln/GO-2026-5856)).
- Bump Go toolchain to 1.26.7. This clears the four standard library advisories `govulncheck` reports against 1.26.5: [GO-2026-6218](https://pkg.go.dev/vuln/GO-2026-6218) (`net/url`), [GO-2026-6090](https://pkg.go.dev/vuln/GO-2026-6090) (`crypto/tls`), [GO-2026-5972](https://pkg.go.dev/vuln/GO-2026-5972) (`encoding/asn1`), and [GO-2026-5026](https://pkg.go.dev/vuln/GO-2026-5026) (`net/http`).
- Bump Go toolchain to 1.26.9. This clears the nine standard library advisories `govulncheck` reports against 1.26.7: seven in `net/http` ([GO-2026-6603](https://pkg.go.dev/vuln/GO-2026-6603), [GO-2026-6605](https://pkg.go.dev/vuln/GO-2026-6605), [GO-2026-6610](https://pkg.go.dev/vuln/GO-2026-6610), [GO-2026-6611](https://pkg.go.dev/vuln/GO-2026-6611), [GO-2026-6612](https://pkg.go.dev/vuln/GO-2026-6612), [GO-2026-6613](https://pkg.go.dev/vuln/GO-2026-6613), [GO-2026-6617](https://pkg.go.dev/vuln/GO-2026-6617)), [GO-2026-6607](https://pkg.go.dev/vuln/GO-2026-6607) in `crypto/tls`, and [GO-2026-6608](https://pkg.go.dev/vuln/GO-2026-6608) in `net/textproto`.
- Bump Go toolchain to 1.26.10. This clears [GO-2026-6809](https://pkg.go.dev/vuln/GO-2026-6809), which `govulncheck` reports against 1.26.9 for `x509.Certificate.Verify` in `crypto/x509`.
- Bump Go toolchain to 1.26.11. This clears [GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859), which `govulncheck` reports against 1.26.10 in `net/http`.
- Breaking: `Ge`/`Le` on `MCRPrefixListEntry` and `NATGatewayPrefixListEntry` are now `*int`. Map unset to `nil`, not `PtrTo(0)`. This fixes `ge`/`le` on both prefix lists: MCR sent numbers where the API declares strings, and both dropped a deliberate 0. A 0 is now sent, and the API rejects it on any prefix except `0.0.0.0/0` and `::/0`. `ModifyMCRPrefixFilterList` now returns `ErrMCRPrefixFilterListNil` for a nil list.
- Breaking: the `MCRLookingGlassService` route methods now call the real endpoints under `/v2/product/mcr2/{productUid}/diagnostics/routes/`. The old `lookingGlass` paths never existed, so every call returned 404.
- Breaking: `ListIPRoutes`, `ListIPRoutesWithFilter`, `ListBGPRoutes`, `ListBGPRoutesWithFilter`, and `ListBGPNeighborRoutes` now submit an asynchronous operation and poll for the result. The `List*Async`, `GetAsync*`, and `WaitForAsync*` route methods are removed.
- Breaking: `ListBGPSessions` is removed. The API has no BGP sessions endpoint.
- Breaking: `ListIPRoutesRequest.Protocol` is removed. The API has no protocol filter.
- Breaking: `ListBGPNeighborRoutesRequest.SessionID` is replaced by `PeerIPAddress`, and `IPFilter` is removed. `Direction` is now required and validated, and its type changes from `LookingGlassRouteDirection` to `string`. Use `BGPRouteDirectionReceived` (`"RECEIVED"`) or `BGPRouteDirectionAdvertised` (`"ADVERTISED"`); the old lowercase `"received"` and `"advertised"` literals still compile and now fail at runtime with `ErrMCRDiagnosticsDirectionInvalid`.
- Breaking: `LookingGlassIPRoute` and `LookingGlassBGPRoute` now match the API schemas, so every field access needs review. `NextHop` is a struct carrying the next hop IP and its VXC, and the optional `*int` counters are plain `int`. `LookingGlassIPRoute` keeps only `Prefix`, `Protocol` (now a `string`), `Metric`, `NextHop`, and the new `Distance`; every other field is gone. On `LookingGlassBGPRoute`, `ASPath` is now a `string`, and `Age`, `VXCID`, `VXCName`, `NeighborIP`, and `NeighborASN` are gone.
- Breaking: `ListBGPNeighborRoutes` now returns `[]*LookingGlassBGPRoute`. `LookingGlassBGPNeighborRoute` is removed, because both BGP endpoints return the same shape.
- Breaking: the types behind the removed methods are gone too: `RouteProtocol` and its constants, `LookingGlassRouteDirection` and its constants, `BGPSessionStatus`, `LookingGlassBGPSession`, `ListBGPSessionsRequest`, `LookingGlassAsyncStatus`, `LookingGlassAsyncJob`, `AsyncIPRoutesData`, `AsyncBGPNeighborRoutesData`, and every exported `LookingGlass*Response` envelope.
- The nil-request guards on `ListIPRoutesWithFilter`, `ListBGPRoutesWithFilter`, and `ListBGPNeighborRoutes` now return `ErrListIPRoutesRequestNil`, `ErrListBGPRoutesRequestNil`, and `ErrListBGPNeighborRoutesRequestNil`, so callers can use `errors.Is` instead of matching the message.
- `CheckPortVLANAvailability` now returns the response body read error instead of a stale nil error. A truncated or reset body previously came back as `(false, nil)`, which callers read as "VLAN not available".
- `GetVXC` now decodes `ipRoutes`, `bgpConnections` and `dhcpPools` on a vrouter interface when the API sends a single entry as a bare object instead of an array. Previously this failed with a JSON unmarshal error. A null element, an empty object element and a bare empty object all decode to no entry, because each of these types has required fields and a blank entry would read as a real one.
- `ListMVEImages` and `ListProductResourceTags` now return `ErrMVEImagesResponseEmpty` and `ErrProductResourceTagsResponseEmpty` instead of panicking with a nil pointer dereference when a 2xx response carries a null `data` envelope. An envelope without the inner list (for example `"data": {}`) remains a valid empty result, as the API spec allows.
- `BuyPort`, `BuyMCR`, `BuyMVE`, `BuyVXC` and `BuyIX` now return the order response with the error when the provisioning wait fails. Previously they returned nil, and the caller lost the UIDs of an order that went through. The error text is unchanged. A caller that checks the error before it reads the response sees no change.
- `Do` now closes the response body when it returns an error. `ManageProductLock`, `ValidateProductOrder`, `UpdateProductResourceTags`, `DeleteMCRPrefixFilterList`, `ModifyMCRPrefixFilterList`, `UpdateMCRWithAddOn`, `UpdateMCRIPsecAddOn` and `UpdateServiceKey` now drain and close the body on success. Previously, on HTTP/1.1, a successful call to one of these methods held its connection until the request context ended. A response that `Do` failed to decode did the same. HTTP/2 connections, which Go's default transport uses with the Megaport API, were not affected.
- `DeleteNATGateway` now drains and closes the response body when it deletes a gateway in DESIGN state. Previously, on HTTP/1.1, it closed the body unread, and the transport dropped the connection instead of reusing it.
- Breaking: `DeleteProduct`, `DeleteVXC` and `DeleteIX` now return `ErrCancelLaterNotAllowed` when `DeleteNow` is false, and `RestoreProduct`, `RestorePort` and `RestoreMCR` now return `ErrRestoreNotAllowed`. None of them sends a request. The API removed both actions, and these calls already failed with a 403 permission error. The restore methods are deprecated. `ErrTransitVXCCancelLaterNotAllowed` is deprecated too, and `DeleteVXC` no longer returns it.
- A VXC read now decodes an IBM CSP connection to `CSPConnectionIBM` when it is the VXC's only CSP connection. The API sends that connection as a bare object, which used to decode to `CSPConnectionOther`.
- Breaking: `OutageEvent.Notices` is now `[]OutageEventNotice` instead of `[]string`, with `Description`, `CreatedDate` and `NextUpdate` fields. The API sends each notice as an object, and every outage has at least one. `GetOutageEvents` used to fail with a JSON unmarshal error on any response that contained an outage.
- The `WaitForProvision` and `WaitForUpdate` waits on `BuyPort`, `BuyMCR`, `BuyMVE`, `BuyVXC`, `BuyIX`, `BuyDCI`, `ModifyPort`, `ModifyMCR`, `ModifyMVE`, `UpdateVXC` and `UpdateIX`, and `WaitForMCRReady`, check the status once more when the wait time ends. A product that turned ready in the last 30 seconds used to fail with `time expired` about half the time when the wait time was a multiple of 30 seconds, which includes the 5-minute default.

# 1.0.0 Release

## New Features
- All API methods now take `context`
- More configurable 
    - Custom HTTP client support
    - Structured logging is configurable and is handled using the `slog` package
- Documentation is improved
- Errors are easier to work with and are defined at the package level
- All APIs are now available in the `megaport` package rather than multiple packages in the `service` directory
- General code cleanup and linting rule enforcement 
- Missing types have been implemented

# 0.2.0 Release

## New Features
- X-Auth tokens are being deprecated from October 2023, authentication has been updated to
  support API keys in addition to username/password.

  NOTE: The username & password is being deprecated and will be removed from v0.3.0

# 0.1.16 Release

## New Features
 - Support for MCR contract term.
 - Oracle partner support and OCI VXC connectivity. Credit @aszynkow

# 0.1.15 Release

## New Features
 - Support for extracting AWS Hosted Connection ID's.

# 0.1.14 Release

## New Features
 - Support for filtering Partner Megaports by Diversity Zone.

# 0.1.13 Release

## New Features
 - Support for MCR Prefix Filter Lists.
 - Support for BGP Peer Filters and BGP Prefix Filters on VXC's.

# 0.1.12 Release

## New Features
 - Support for manually supplying peering values for Azure VXC's.

# 0.1.11 Release

## New Features
 - Add GetPorts functionality. Credit @daniel-noland

# 0.1.10 Release

## Changes
 - Move MarshallMcrAEndConfig to megaport/terraform-provider-megaport. Credit @daniel-noland

# 0.1.9 Release

## New Features
 - Add optional connection name attribute for AWS connections. Credit @ngarratt
 - Add import support for pre-existing AWS connections. Credit @ngarratt

# 0.1.8 Release

## New Features
 - PartnerConfigInterface (MCR A end configuration in VXC) handles static ip routes

# 0.1.7 Release

## New Features
 - Add NAT support for MCR VXC Connections.

# 0.1.6 Release

## New Features
 - Migrate BGP Connection support from AWS-VXC to all VXC Connections.

## Changes
 - VXC type resources now expect aEnd and bEnd configuration objects to represent these configurations.

# 0.1.5 Release

## New Features
 - Add BGP Connection support for AWS VXC Connections

## Changes
 - Rewrite and rename BuyAWSHostedVIF to BuyAWSVXC to handle new parameters and use cases

# 0.1.4 Release

## Changes
 - Fix marshalling issue with VirtualRouter in VXCResource.

# 0.1.3-beta Release

## New Features
 - Optionally Specify the Google Interconnect Location when creating a GCP Connection. Credit @kdw174

# 0.1.2-beta Release

Welcome to the first release of the `megaportgo` library!

## New Features
 - Support for the following Megaport Products has been added:
   - Ports (Single and LAG).
   - VXC.
   - MCR2.
   - AWS Hosted VIF and Hosted Connection.
   - Google Cloud Interconnect.
   - Azure ExpressRoute

 - The following lookup functionality is available:
   - Locations.
   - Partners Ports.

## Changes
 - (added in 0.1.2) Changed the `WaitForPortProvisioning` function so that it considers
   "LIVE" or "CONFIGURED" as an active status.

## Notes
This product is a `beta` release, please test all your changes in the
Megaport staging environment before running on Production. Details can
be found in the documentation. If you run into any issues, please log
an issue on GitHub issues.
