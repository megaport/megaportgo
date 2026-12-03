package megaport

import (
	"encoding/json"
	"errors"
	"time"
)

// IP address family values accepted by the API.
const (
	IPAddressFamilyIPv4 = "IPV4"
	IPAddressFamilyIPv6 = "IPV6"
)

// IPAddressTermMonths is the only contract term an IP Address block can be
// ordered on. Blocks roll to month-to-month at the end of the term.
const IPAddressTermMonths = 12

// Errors returned by the IP Address service.
var (
	ErrIPAddressRequestNil            = errors.New("ip address request cannot be nil")
	ErrIPAddressNameRequired          = errors.New("ip address name is required")
	ErrIPAddressMetroIDRequired       = errors.New("ip address metroId must be a positive integer")
	ErrIPAddressIPFamilyRequired      = errors.New("ip address ipFamily must be IPV4 or IPV6")
	ErrIPAddressMaskLengthRequired    = errors.New("ip address maskLength must be a positive integer")
	ErrIPAddressProductUIDRequired    = errors.New("ip address productUid is required")
	ErrIPAddressVXCProductUIDRequired = errors.New("transit vxcProductUid is required")
	ErrIPAddressLinkTargetsRequired   = errors.New("at least one ip address productUid is required")
	ErrIPAddressOrderResponseEmpty    = errors.New("ip address order response contained no data")
	// ErrIPAddressBuyPendingApproval is returned when a buy is accepted but held
	// for partner approval (HTTP 202). The block stays in DESIGN and is not
	// provisioned, so callers should surface this rather than wait for a network.
	ErrIPAddressBuyPendingApproval = errors.New("ip address purchase is pending partner approval")
)

// CreateIPAddressRequest is the body for POST /v3/products/ip_addresses. It
// creates a DESIGN-state block only; the block is provisioned and allocated a
// network after it is purchased with BuyIPAddress.
type CreateIPAddressRequest struct {
	Name       string `json:"name"`
	MetroID    int    `json:"metroId"`
	IPFamily   string `json:"ipFamily"`
	MaskLength int    `json:"maskLength"`
	Term       int    `json:"term"`
	// AutoRenewTerm is optional; leave it nil to use the company's auto renew
	// default.
	AutoRenewTerm              *bool         `json:"autoRenewTerm,omitempty"`
	ProjectedUtilizationMonths int           `json:"projectedUtilizationMonths,omitempty"`
	Purpose                    string        `json:"purpose,omitempty"`
	Remark                     string        `json:"remark,omitempty"`
	ServiceLevelReference      string        `json:"serviceLevelReference,omitempty"`
	ResourceTags               []ResourceTag `json:"resourceTags,omitempty"`
	ProjectUID                 string        `json:"projectUid,omitempty"`
	// VXCProductUids are transit VXCs to link to the block. They are stored as
	// pending and applied automatically when the block is purchased.
	VXCProductUids []string `json:"vxcProductUids,omitempty"`
}

// UpdateIPAddressRequest is the body for PUT /v3/products/ip_addresses/{uid}.
// While the block is in DESIGN every field is editable; after ordering only the
// name, service level reference, auto renew term, resource tags and term
// (re-term) change, and the remaining fields must match the current config.
//
// The update replaces the block's state with what is sent. In DESIGN, leaving
// out Purpose, Remark or ProjectedUtilizationMonths clears them rather than
// leaving them unchanged, since those fields are not pointers. The nullable
// fields (AutoRenewTerm, ServiceLevelReference, Term, VXCProductUids) use
// pointers so an omitted value leaves them unchanged.
type UpdateIPAddressRequest struct {
	ProductUID                 string  `json:"-"`
	Name                       string  `json:"name"`
	MetroID                    int     `json:"metroId"`
	IPFamily                   string  `json:"ipFamily"`
	MaskLength                 int     `json:"maskLength"`
	AutoRenewTerm              *bool   `json:"autoRenewTerm,omitempty"`
	ProjectedUtilizationMonths int     `json:"projectedUtilizationMonths,omitempty"`
	Purpose                    string  `json:"purpose,omitempty"`
	Remark                     string  `json:"remark,omitempty"`
	ServiceLevelReference      *string `json:"serviceLevelReference,omitempty"`
	// ResourceTags replaces the block's tags on every update. An omitted or
	// empty list clears all existing tags, so always send the full set to keep
	// them.
	ResourceTags []ResourceTag `json:"resourceTags,omitempty"`
	ProjectUID   string        `json:"projectUid,omitempty"`
	// Term re-terms the block to a new contract of this many months starting
	// today; only 12 is offered. Sending the current term back on an update
	// (such as a rename) restarts the contract, so leave it nil to keep the
	// existing contract.
	Term *int `json:"term,omitempty"`
	// VXCProductUids replaces the block's pending VXC links while it is in
	// DESIGN. Leave nil to keep them unchanged; a pointer to an empty slice
	// clears them.
	VXCProductUids *[]string `json:"vxcProductUids,omitempty"`
}

// BuyIPAddressRequest purchases a block that was created with CreateIPAddress,
// kicking off provisioning. Set WaitForProvision to block until the network is
// allocated.
type BuyIPAddressRequest struct {
	ProductUID string
	// WaitForProvision, when true, polls until the block is live and its
	// network has been allocated before returning.
	WaitForProvision bool
	// WaitForTime caps how long to wait for provisioning. Defaults to 5 minutes.
	WaitForTime time.Duration
}

// IPAddress is a standalone IP address block. The assigned network (IPNetwork)
// is empty until the block is allocated during provisioning.
type IPAddress struct {
	ProductUID                 string        `json:"productUid"`
	ProductShortUID            string        `json:"productShortUid"`
	ProductName                string        `json:"productName"`
	ProductType                string        `json:"productType"`
	WellKnownSupplier          string        `json:"wellKnownSupplier"`
	ProvisioningStatus         string        `json:"provisioningStatus"`
	IPFamily                   string        `json:"ipFamily"`
	MaskLength                 int           `json:"maskLength"`
	IPNetwork                  string        `json:"ipNetwork"`
	MetroID                    int           `json:"metroId"`
	Term                       int           `json:"term"`
	AutoRenewTerm              bool          `json:"autoRenewTerm"`
	ServiceLevelReference      string        `json:"serviceLevelReference"`
	Purpose                    string        `json:"purpose"`
	ProjectedUtilizationMonths int           `json:"projectedUtilizationMonths"`
	Remark                     string        `json:"remark"`
	ProjectUID                 string        `json:"projectUid"`
	ContractEndDate            string        `json:"contractEndDate"`
	CreateDate                 string        `json:"createDate"`
	CreatedBy                  string        `json:"createdBy"`
	Locked                     bool          `json:"locked"`
	AdminLocked                bool          `json:"adminLocked"`
	OrderApprovalStatus        string        `json:"orderApprovalStatus"`
	ResourceTags               []ResourceTag `json:"resourceTags"`
}

// ipAddressResponse is the API envelope for a single block.
type ipAddressResponse struct {
	Message string    `json:"message"`
	Terms   string    `json:"terms"`
	Data    IPAddress `json:"data"`
}

// ipAddressListResponse is the API envelope for a list of blocks.
type ipAddressListResponse struct {
	Message string       `json:"message"`
	Terms   string       `json:"terms"`
	Data    []*IPAddress `json:"data"`
}

// ipAddressOrderItem is the payload expected by /v3/networkdesign/validate and
// /v3/networkdesign/buy. The endpoints accept an array of items.
type ipAddressOrderItem struct {
	ProductUID string `json:"productUid"`
}

// ipAddressOrderEnvelope is the API response envelope for buy. The data is not
// parsed further; the block is read back with GetIPAddress.
type ipAddressOrderEnvelope struct {
	Message string            `json:"message"`
	Terms   string            `json:"terms"`
	Data    []json.RawMessage `json:"data"`
}

// IPAddressOrderPrice is the pricing preview returned by
// POST /v3/networkdesign/validate.
type IPAddressOrderPrice struct {
	HourlySetup          float64 `json:"hourlySetup"`
	DailySetup           float64 `json:"dailySetup"`
	MonthlySetup         float64 `json:"monthlySetup"`
	HourlyRate           float64 `json:"hourlyRate"`
	DailyRate            float64 `json:"dailyRate"`
	MonthlyRate          float64 `json:"monthlyRate"`
	FixedRecurringCharge float64 `json:"fixedRecurringCharge"`
	Currency             string  `json:"currency"`
	ProductType          string  `json:"productType"`
}

// IPAddressValidateResult is a single entry returned by
// POST /v3/networkdesign/validate.
type IPAddressValidateResult struct {
	ProductUID  string              `json:"productUid"`
	ProductType string              `json:"productType"`
	Price       IPAddressOrderPrice `json:"price"`
}

// ipAddressValidateEnvelope is the API response envelope for validate.
type ipAddressValidateEnvelope struct {
	Message string                     `json:"message"`
	Terms   string                     `json:"terms"`
	Data    []*IPAddressValidateResult `json:"data"`
}

// LinkIPAddressVxcRequest is the body for POST /v3/products/ip_addresses/links.
type LinkIPAddressVxcRequest struct {
	VXCProductUID        string   `json:"vxcProductUid"`
	IPAddressProductUids []string `json:"ipAddressProductUids"`
}

// UnlinkIPAddressVxcRequest identifies the IP Address blocks to unlink from a
// transit VXC. These are sent as query parameters, not a body.
type UnlinkIPAddressVxcRequest struct {
	VXCProductUID        string
	IPAddressProductUids []string
}

// IPAddressVxcLink is a link between an IP Address block and a transit VXC.
// Pending is true for a link stored while the block is still in DESIGN.
type IPAddressVxcLink struct {
	IPProductUID  string `json:"ipProductUid"`
	VXCProductUID string `json:"vxcProductUid"`
	IPNetwork     string `json:"ipNetwork"`
	Pending       bool   `json:"pending"`
}

// ipAddressVxcLinksResponse is the API envelope for a list of links.
type ipAddressVxcLinksResponse struct {
	Message string              `json:"message"`
	Terms   string              `json:"terms"`
	Data    []*IPAddressVxcLink `json:"data"`
}
