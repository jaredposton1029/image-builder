package manifest

import (
	"errors"
	"fmt"
	"slices"

	"github.com/osbuild/image-builder/pkg/container"
	"github.com/osbuild/image-builder/pkg/osbuild"
	"github.com/osbuild/image-builder/pkg/platform"
)

// OSFromContainer represents a pipeline that deploys an OS tree from a container.
type OSFromContainer struct {
	Base
	platform platform.Platform

	SourceContainer *container.SourceSpec

	// PayloadContainers is an optional slice of container to embed in the image's
	// container storage (e.g., for bootc installer ISOs that need the
	// payload containers available at install time).
	PayloadContainers []container.SourceSpec

	sourceContainerSpec   *container.Spec
	payloadContainerSpecs []container.Spec
}

var _ Pipeline = (*OSFromContainer)(nil)

func NewOSFromContainer(name string, build Build, srcContainer *container.SourceSpec, platform platform.Platform) *OSFromContainer {
	p := &OSFromContainer{
		Base:            NewBase(name, build),
		platform:        platform,
		SourceContainer: srcContainer,
	}
	build.addDependent(p)
	return p
}

// Platform satisfies TreePipeline interface for OSFromContainer
func (p *OSFromContainer) Platform() platform.Platform {
	return p.platform
}

func (p *OSFromContainer) getContainerSources() []container.SourceSpec {
	sources := []container.SourceSpec{*p.SourceContainer}
	if len(p.PayloadContainers) > 0 {
		sources = slices.Concat(sources, p.PayloadContainers)
	}
	return sources
}

func (p *OSFromContainer) getContainerSpecs() []container.Spec {
	specs := []container.Spec{*p.sourceContainerSpec}
	if len(p.payloadContainerSpecs) > 0 {
		specs = slices.Concat(specs, p.payloadContainerSpecs)
	}
	return specs
}

func (p *OSFromContainer) serializeStart(inputs Inputs) error {
	if p.sourceContainerSpec != nil {
		return errors.New("OSFromContainer: double call to serializeStart()")
	}
	expectedContainers := 1
	if len(p.PayloadContainers) > 0 {
		expectedContainers += len(p.PayloadContainers)
	}
	if len(inputs.Containers) < 1 {
		return errors.New("OSFromContainer: no container in inputs")
	}
	if len(inputs.Containers) != expectedContainers {
		return fmt.Errorf("OSFromContainer: expected %d containers in inputs, got %d", expectedContainers, len(inputs.Containers))
	}
	// The first container is the source container for deployment
	p.sourceContainerSpec = &inputs.Containers[0]
	// The second container (if present) is the payload container to embed in storage
	if len(inputs.Containers) > 1 {
		p.payloadContainerSpecs = inputs.Containers[1:]
	}
	return nil
}

func (p *OSFromContainer) serializeEnd() {
	p.sourceContainerSpec = nil
	p.payloadContainerSpecs = nil
}

func (p *OSFromContainer) serialize() (osbuild.Pipeline, error) {
	if p.sourceContainerSpec == nil {
		return osbuild.Pipeline{}, fmt.Errorf("OSFromContainer: serialization not started")
	}

	pipeline, err := p.Base.serialize()
	if err != nil {
		return osbuild.Pipeline{}, err
	}

	image := osbuild.NewContainersInputForSingleSource(*p.sourceContainerSpec)
	stage, err := osbuild.NewContainerDeployStage(image, &osbuild.ContainerDeployOptions{RemoveSignatures: true})
	if err != nil {
		return pipeline, err
	}
	pipeline.AddStage(stage)

	// Embed payload container in container storage
	if len(p.payloadContainerSpecs) > 0 {
		for _, stage := range osbuild.GenContainerStorageStages("", p.payloadContainerSpecs) {
			pipeline.AddStage(stage)
		}
	}

	return pipeline, nil
}
