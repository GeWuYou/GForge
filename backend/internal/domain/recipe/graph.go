// Copyright (c) 2026 GeWuYou
// SPDX-License-Identifier: Apache-2.0

package recipe

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"sort"
	"strings"

	"github.com/GeWuYou/GForge/internal/domain"
)

type nodeState struct {
	img        *image.NRGBA
	digest     string
	reportJSON []byte
	metadata   map[string]any
	auditFail  bool
}

// ValidateGraph validates nodes, ops, ports, outputs, and acyclic structure, returning the
// deterministic Kahn topological execution order of node IDs.
func ValidateGraph(spec RecipeGraphSpec) ([]string, error) {
	if strings.TrimSpace(spec.ID) == "" {
		return nil, domain.InvalidInputError("recipe graph id is required", nil)
	}
	nodesByID, inDegree, err := validateGraphNodes(spec.Nodes)
	if err != nil {
		return nil, err
	}
	adj, err := validateGraphEdges(spec.Edges, nodesByID, inDegree)
	if err != nil {
		return nil, err
	}
	if err := validateGraphOutputs(spec.Outputs, nodesByID); err != nil {
		return nil, err
	}
	return kahnSort(inDegree, adj)
}

func validateGraphNodes(nodes []RecipeNode) (map[string]RecipeNode, map[string]int, error) {
	if len(nodes) == 0 {
		return nil, nil, domain.InvalidInputError("recipe graph requires at least one node", nil)
	}
	nodesByID := make(map[string]RecipeNode, len(nodes))
	inDegree := make(map[string]int, len(nodes))
	for _, n := range nodes {
		id := strings.TrimSpace(n.ID)
		if id == "" {
			return nil, nil, domain.InvalidInputError("recipe node id is required", nil)
		}
		if _, dup := nodesByID[id]; dup {
			return nil, nil, domain.InvalidInputError(fmt.Sprintf("duplicate recipe node id %q", id), nil)
		}
		if !IsValidOp(n.Op) {
			return nil, nil, domain.InvalidInputError(fmt.Sprintf("unsupported recipe op %q on node %q", n.Op, id), nil)
		}
		nodesByID[id] = n
		inDegree[id] = 0
	}
	return nodesByID, inDegree, nil
}

func validateGraphEdges(edges []RecipeEdge, nodesByID map[string]RecipeNode, inDegree map[string]int) (map[string][]string, error) {
	adj := make(map[string][]string, len(nodesByID))
	usedPorts := make(map[string]map[string]bool, len(nodesByID))
	for _, e := range edges {
		if _, ok := nodesByID[e.From]; !ok {
			return nil, domain.InvalidInputError(fmt.Sprintf("edge references unknown source node %q", e.From), nil)
		}
		dstNode, ok := nodesByID[e.To]
		if !ok {
			return nil, domain.InvalidInputError(fmt.Sprintf("edge references unknown target node %q", e.To), nil)
		}
		if e.From == e.To {
			return nil, domain.InvalidInputError(fmt.Sprintf("recipe graph contains a cycle involving self-edge on %q", e.From), nil)
		}
		port, err := normalizeInputPort(dstNode.Op, e.ToPort)
		if err != nil {
			return nil, domain.InvalidInputError(fmt.Sprintf("node %q: %v", dstNode.ID, err), nil)
		}
		if usedPorts[dstNode.ID] == nil {
			usedPorts[dstNode.ID] = make(map[string]bool)
		}
		if usedPorts[dstNode.ID][port] {
			return nil, domain.InvalidInputError(fmt.Sprintf("node %q port %q already connected", dstNode.ID, port), nil)
		}
		usedPorts[dstNode.ID][port] = true
		adj[e.From] = append(adj[e.From], e.To)
		inDegree[e.To]++
	}
	return adj, nil
}

func validateGraphOutputs(outputs []RecipeOutput, nodesByID map[string]RecipeNode) error {
	for _, out := range outputs {
		if _, ok := nodesByID[out.NodeID]; !ok {
			return domain.InvalidInputError(fmt.Sprintf("output %q references unknown node %q", out.Name, out.NodeID), nil)
		}
		if strings.TrimSpace(out.Name) == "" {
			return domain.InvalidInputError("recipe output name is required", nil)
		}
		if out.Format != "" && out.Format != "png" && out.Format != "json" {
			return domain.InvalidInputError(fmt.Sprintf("unsupported recipe output format %q", out.Format), nil)
		}
	}
	return nil
}

func normalizeInputPort(op, rawPort string) (string, error) {
	port := strings.ToLower(strings.TrimSpace(rawPort))
	if op == OpSourceImage {
		return "", fmt.Errorf("source_image node accepts no input edges")
	}
	if op == OpComposite {
		switch port {
		case "", "in", "base":
			return "base", nil
		case "overlay", "over", "fg":
			return "overlay", nil
		default:
			return "", fmt.Errorf("composite expects input port base or overlay, got %q", rawPort)
		}
	}
	if port == "" || port == "in" || port == "image" {
		return "in", nil
	}
	return "", fmt.Errorf("op %s expects input port 'in', got %q", op, rawPort)
}

func kahnSort(inDegree map[string]int, adj map[string][]string) ([]string, error) {
	ready := make([]string, 0, len(inDegree))
	for id, deg := range inDegree {
		if deg == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(inDegree))
	for len(ready) > 0 {
		cur := ready[0]
		ready = ready[1:]
		order = append(order, cur)
		neighbors := append([]string(nil), adj[cur]...)
		sort.Strings(neighbors)
		for _, nxt := range neighbors {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				ready = append(ready, nxt)
				sort.Strings(ready)
			}
		}
	}
	if len(order) != len(inDegree) {
		var cyc []string
		for id, deg := range inDegree {
			if deg > 0 {
				cyc = append(cyc, id)
			}
		}
		sort.Strings(cyc)
		return nil, domain.InvalidInputError(fmt.Sprintf("recipe graph contains a cycle involving: %s", strings.Join(cyc, ", ")), nil)
	}
	return order, nil
}

// ComputeNodeDigest computes a deterministic SHA-256 content digest for node given its upstream
// input port digests and optional external asset digest (such as source image or palette hash).
func ComputeNodeDigest(node RecipeNode, inputDigests map[string]string, extraDigest string) string {
	type canonical struct {
		Op     string            `json:"op"`
		Params map[string]any    `json:"params,omitempty"`
		Inputs map[string]string `json:"inputs,omitempty"`
		Extra  string            `json:"extra,omitempty"`
	}
	raw, _ := json.Marshal(canonical{
		Op:     node.Op,
		Params: node.Params,
		Inputs: inputDigests,
		Extra:  extraDigest,
	})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ExecuteGraph evaluates spec non-destructively in deterministic topological order.
// It never writes or mutates source image files; outputs are returned in-memory in ExecutionReport.
func ExecuteGraph(ctx context.Context, spec RecipeGraphSpec, env ExecutionEnv, opts ExecuteOptions) (ExecutionReport, error) {
	fullOrder, err := ValidateGraph(spec)
	if err != nil {
		return ExecutionReport{}, err
	}
	nodesByID := make(map[string]RecipeNode, len(spec.Nodes))
	for _, n := range spec.Nodes {
		nodesByID[n.ID] = n
	}

	incoming := buildIncomingEdges(spec.Edges, nodesByID)
	execOrder, err := filterOrderForTarget(fullOrder, incoming, opts.TargetNodeID)
	if err != nil {
		return ExecutionReport{}, err
	}

	states := make(map[string]nodeState, len(execOrder))
	results := make([]NodeExecutionResult, 0, len(execOrder))
	allPassed := true

	for _, id := range execOrder {
		if err := ctx.Err(); err != nil {
			return ExecutionReport{}, err
		}
		node := nodesByID[id]
		inDigests := make(map[string]string, len(incoming[id]))
		inImgs := make(map[string]*image.NRGBA, len(incoming[id]))
		for port, fromID := range incoming[id] {
			st := states[fromID]
			inDigests[port] = st.digest
			inImgs[port] = st.img
		}

		if opts.DryRun {
			dig := ComputeNodeDigest(node, inDigests, "")
			states[id] = nodeState{digest: dig}
			results = append(results, NodeExecutionResult{
				NodeID:  id,
				Op:      node.Op,
				Digest:  dig,
				Skipped: true,
			})
			continue
		}

		st, execErr := executeSingleNode(ctx, node, inImgs, inDigests, env)
		if execErr != nil {
			return ExecutionReport{}, fmt.Errorf("recipe node %q (%s): %w", id, node.Op, execErr)
		}
		if st.auditFail {
			allPassed = false
		}
		states[id] = st
		res, encErr := buildNodeResult(node, st)
		if encErr != nil {
			return ExecutionReport{}, encErr
		}
		results = append(results, res)
	}

	outputs, err := collectGraphOutputs(spec, opts, states)
	if err != nil {
		return ExecutionReport{}, err
	}
	return ExecutionReport{
		RecipeID:         spec.ID,
		TargetNodeID:     opts.TargetNodeID,
		DryRun:           opts.DryRun,
		TopologicalOrder: execOrder,
		NodeResults:      results,
		Outputs:          outputs,
		Passed:           allPassed,
	}, nil
}

func buildIncomingEdges(edges []RecipeEdge, nodesByID map[string]RecipeNode) map[string]map[string]string {
	inc := make(map[string]map[string]string, len(nodesByID))
	for _, e := range edges {
		port, _ := normalizeInputPort(nodesByID[e.To].Op, e.ToPort)
		if inc[e.To] == nil {
			inc[e.To] = make(map[string]string)
		}
		inc[e.To][port] = e.From
	}
	return inc
}

func filterOrderForTarget(fullOrder []string, incoming map[string]map[string]string, target string) ([]string, error) {
	t := strings.TrimSpace(target)
	if t == "" {
		return fullOrder, nil
	}
	found := false
	for _, id := range fullOrder {
		if id == t {
			found = true
			break
		}
	}
	if !found {
		return nil, domain.NotFoundError(fmt.Sprintf("target node %q not found in recipe graph", t), nil)
	}
	needed := map[string]bool{t: true}
	queue := []string{t}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, fromID := range incoming[cur] {
			if !needed[fromID] {
				needed[fromID] = true
				queue = append(queue, fromID)
			}
		}
	}
	filtered := make([]string, 0, len(needed))
	for _, id := range fullOrder {
		if needed[id] {
			filtered = append(filtered, id)
		}
	}
	return filtered, nil
}

func executeSingleNode(
	ctx context.Context,
	node RecipeNode,
	inImgs map[string]*image.NRGBA,
	inDigests map[string]string,
	env ExecutionEnv,
) (nodeState, error) {
	switch node.Op {
	case OpSourceImage:
		return execSourceImage(ctx, node, inDigests, env)
	case OpChromaKey:
		return execChromaKey(node, inImgs, inDigests)
	case OpCropTrim:
		return execCropTrim(node, inImgs, inDigests)
	case OpResizeNearest:
		return execResize(node, inImgs, inDigests, false)
	case OpResizeBilinear:
		return execResize(node, inImgs, inDigests, true)
	case OpOutline:
		return execOutline(node, inImgs, inDigests)
	case OpPaletteRemap:
		return execPaletteRemap(ctx, node, inImgs, inDigests, env)
	case OpColorAdjust:
		return execColorAdjust(node, inImgs, inDigests)
	case OpComposite:
		return execComposite(node, inImgs, inDigests)
	case OpFlipMirror:
		return execFlipMirror(node, inImgs, inDigests)
	case OpSpritesheetGrid:
		return execSpritesheetGrid(node, inImgs, inDigests)
	case OpAuditLayers:
		return execAuditLayers(node, inImgs, inDigests)
	default:
		return nodeState{}, domain.InvalidInputError(fmt.Sprintf("unsupported op %q", node.Op), nil)
	}
}

func buildNodeResult(node RecipeNode, st nodeState) (NodeExecutionResult, error) {
	res := NodeExecutionResult{
		NodeID:     node.ID,
		Op:         node.Op,
		Digest:     st.digest,
		ReportJSON: st.reportJSON,
		Metadata:   st.metadata,
	}
	if st.img != nil {
		res.Width = st.img.Bounds().Dx()
		res.Height = st.img.Bounds().Dy()
		pngBytes, err := encodeDeterministicPNG(st.img)
		if err != nil {
			return NodeExecutionResult{}, err
		}
		res.PNGBytes = pngBytes
	}
	return res, nil
}

func collectGraphOutputs(spec RecipeGraphSpec, opts ExecuteOptions, states map[string]nodeState) ([]GraphOutputArtifact, error) {
	if opts.DryRun {
		return []GraphOutputArtifact{}, nil
	}
	specs := selectOutputSpecs(spec.Outputs, opts.TargetNodeID)
	out := make([]GraphOutputArtifact, 0, len(specs))
	for _, o := range specs {
		st, ok := states[o.NodeID]
		if !ok {
			continue
		}
		art, err := materializeOutputArtifact(o, st)
		if err != nil {
			return nil, err
		}
		out = append(out, art)
	}
	return out, nil
}

func selectOutputSpecs(declared []RecipeOutput, targetNodeID string) []RecipeOutput {
	t := strings.TrimSpace(targetNodeID)
	if t == "" {
		return declared
	}
	var matched []RecipeOutput
	for _, o := range declared {
		if o.NodeID == t {
			matched = append(matched, o)
		}
	}
	if len(matched) == 0 {
		return []RecipeOutput{{NodeID: t, Name: t + ".png", Format: "png"}}
	}
	return matched
}

func materializeOutputArtifact(o RecipeOutput, st nodeState) (GraphOutputArtifact, error) {
	format := strings.ToLower(strings.TrimSpace(o.Format))
	if format == "" {
		if len(st.reportJSON) > 0 && strings.HasSuffix(strings.ToLower(o.Name), ".json") {
			format = "json"
		} else {
			format = "png"
		}
	}
	data, w, h, err := encodeOutputPayload(o, format, st)
	if err != nil {
		return GraphOutputArtifact{}, err
	}
	sum := sha256.Sum256(data)
	return GraphOutputArtifact{
		Name:     o.Name,
		NodeID:   o.NodeID,
		Format:   format,
		SHA256:   hex.EncodeToString(sum[:]),
		ByteSize: len(data),
		Width:    w,
		Height:   h,
		Data:     data,
	}, nil
}

func encodeOutputPayload(o RecipeOutput, format string, st nodeState) ([]byte, int, int, error) {
	if format == "json" {
		if len(st.reportJSON) > 0 {
			return st.reportJSON, 0, 0, nil
		}
		raw, err := json.MarshalIndent(st.metadata, "", "  ")
		if err != nil {
			return nil, 0, 0, err
		}
		return append(raw, '\n'), 0, 0, nil
	}
	if st.img == nil {
		return nil, 0, 0, domain.InvalidInputError(fmt.Sprintf("output %q node %q produced no image", o.Name, o.NodeID), nil)
	}
	data, err := encodeDeterministicPNG(st.img)
	if err != nil {
		return nil, 0, 0, err
	}
	return data, st.img.Bounds().Dx(), st.img.Bounds().Dy(), nil
}

func encodeDeterministicPNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode recipe png: %w", err)
	}
	return buf.Bytes(), nil
}
