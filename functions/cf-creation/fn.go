package main

import (
	"context"
	"regexp"

	"github.com/crossplane/crossplane-runtime/v2/pkg/errors"
	"github.com/crossplane/function-sdk-go/logging"
	fnv1 "github.com/crossplane/function-sdk-go/proto/v1"
	"github.com/crossplane/function-sdk-go/request"
	"github.com/crossplane/function-sdk-go/resource"
	"github.com/crossplane/function-sdk-go/resource/composed"
	"github.com/crossplane/function-sdk-go/response"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Function is your composition function.
type Function struct {
	fnv1.UnimplementedFunctionRunnerServiceServer

	log logging.Logger
}

// RunFunction runs the Function.
func (f *Function) RunFunction(_ context.Context, req *fnv1.RunFunctionRequest) (*fnv1.RunFunctionResponse, error) {
	f.log.Info("Running function", "tag", req.GetMeta().GetTag())

	rsp := response.To(req, response.DefaultTTL)

	// Protect any required resources that are present.
	requiredResources, err := request.GetRequiredResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get required resources"))
		return rsp, nil
	}

	// Get the watched resource (Namespace)
	namespace, err := getRequiredResource(requiredResources, "ops.crossplane.io/watched-resource")
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get watched resource"))
		return rsp, nil
	}

	if namespace.GetName() == "" {
		response.Fatal(rsp, errors.New("watched resource has no name"))
		return rsp, nil
	}

	// Get the ConfigMap
	configmap, err := getRequiredResource(requiredResources, "configmap")
	if err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot get configmap"))
		return rsp, nil
	}

	// Skip processing if this namespace has already been processed
	// (marked with completion annotation)
	annotations := namespace.GetAnnotations()
	if annotations["operation.fn.crossplane.io/complete"] == "True" {
		return rsp, nil
	}

	desiredComposed, err := request.GetDesiredComposedResources(req)
	if err != nil {
		response.Fatal(rsp, errors.Wrapf(err, "cannot get desired composed resources from %T", req))
		return rsp, nil
	}

	// Prepare configmap with namespace
	updatedConfigmap, err := updateConfigMap(configmap, namespace)

	// only if the namespace that triggered the watch matches the naming convention then create the new configmap
	if err != nil {
		response.Fatal(rsp, errors.Wrapf(err, "cannot generate updated configmap from %T", req))
	}
	if updatedConfigmap != nil {
		setDesiredResource(desiredComposed, "configmap", updatedConfigmap)
	}

	// Mark namespace operation as complete
	markOperationComplete(namespace)
	setDesiredResource(desiredComposed, "namespace", namespace)

	if err := response.SetDesiredComposedResources(rsp, desiredComposed); err != nil {
		response.Fatal(rsp, errors.Wrap(err, "cannot set desired resources"))
		return rsp, nil
	}
	return rsp, nil
}

// getRequiredResource retrieves a required resource by name from the required resources map
// and cleans metadata (managedFields, UID) to prepare it for desired state.
func getRequiredResource(requiredResources map[string][]resource.Required, name string) (*unstructured.Unstructured, error) {
	resources, found := requiredResources[name]
	if !found {
		return nil, errors.Errorf("required resource with name %q not found", name)
	}
	if len(resources) == 0 {
		return nil, errors.Errorf("required resource %q has no resources", name)
	}
	if resources[0].Resource == nil {
		return nil, errors.Errorf("required resource %q has nil resource", name)
	}
	res := resources[0].Resource
	res.SetManagedFields(nil)
	res.SetUID("")
	return res, nil
}

// setDesiredResource adds a resource to the desired composed resources map.
func setDesiredResource(desiredComposed map[resource.Name]*resource.DesiredComposed, name string, res *unstructured.Unstructured) {
	desiredComposed[resource.Name(name)] = &resource.DesiredComposed{
		Resource: &composed.Unstructured{Unstructured: *res},
	}
}

// markOperationComplete marks the namespace with a completion annotation.
func markOperationComplete(namespace *unstructured.Unstructured) {
	annotations := namespace.GetAnnotations()
	if annotations == nil {
		annotations = make(map[string]string)
	}
	annotations["operation.fn.crossplane.io/complete"] = "True"
	namespace.SetAnnotations(annotations)
}

// update configmap based on namespace naming convention
func updateConfigMap(configMap *unstructured.Unstructured, namespace *unstructured.Unstructured) (*unstructured.Unstructured, error) {
	/*
	****** customize this logic to fullfill your usecase ******
	* This function currently expects a namespace naming convention of {ENVIRONMENT}-{REGION}-{APPLICATION}
	*
	* Example ENVIRONMENTs are:
	* - dev, test, prod
	*
	* Example REGIONs are:
	* - uswest2, useast1, eucentral1
	*
	* APPLICATION - any name for the specific application
	 */

	// regex pattern to check namespace name
	pattern := `^(dev|test|prod)-([a-z]+(?:[0-9])?)-([a-z0-9]+(?:-[a-z0-9]+)*)$`
	re := regexp.MustCompile(pattern)

	// get namespace triggered name from watch operation
	configmapNamespace := namespace.GetName()

	if re.MatchString(configmapNamespace) {
		matches := re.FindStringSubmatch(configmapNamespace)

		if len(matches) == 4 {
			environment := matches[1]
			region := matches[2]
			application := matches[3]

			// update fields for new generated configMap
			configMap.SetNamespace(configmapNamespace)

			// update data fields based on namespace
			data, found, err := unstructured.NestedStringMap(configMap.Object, "data")
			if err != nil {
				return nil, errors.Errorf("Error getting data from default ConfigMap: %v\n", err)
			}

			if !found || data == nil {
				data = make(map[string]string)
			}

			// add new fields from namespace name
			data["region"] = region
			data["environment"] = environment
			data["application"] = application

			// set updated ConfigMap data back
			err = unstructured.SetNestedStringMap(configMap.Object, data, "data")
			if err != nil {
				return nil, errors.Errorf("Error setting data: %v\n", err)
			}

		} else {
			return nil, errors.Errorf("Error parsing namespace name: %s", configmapNamespace)
		}
	} else {
		// namespace name does not match naming convention time to exit
		return nil, nil
	}

	return configMap, nil
}
