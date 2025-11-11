# API

## 生成令牌

调用以下接口生成临时令牌

VNC图形控制台
```
GET /apis/token.dcloud.tydic.io/v1/namespaces/${VMI_NAMESPACE}/virtualmachines/${VMI_NAME}/vnc
```
Serial串行控制台
```
GET /apis/token.dcloud.tydic.io/v1/namespaces/${VMI_NAMESPACE}/virtualmachines/${VMI_NAME}/console
```

其中`${VMI_NAMESPACE}` 和 `${VMI_NAME}` 分别为虚拟机的实例的命名空间和名称。（必填） 

#### 请求参数
- `duration` - 令牌有效期间的持续时间。如果未指定，默认将在10分钟后过期。最小`duration`值为10分钟，没有最大值。
  格式描述: [here](https://pkg.go.dev/time@go1.19.13#ParseDuration):

> A duration string is a possibly signed sequence of
> decimal numbers, each with optional fraction and a unit suffix,
> such as `300ms`, `-1.5h` or `2h45m`.
> Valid time units are `ns`, `us` (or `µs`), `ms`, `s`, `m`, `h`.

#### 返回值
结果是一个JSON对象，包含令牌和过期时间戳：

```json
{
  "token": "eyJhb...",
  "expirationTimestamp": 9999999999
}
```

### Example
```bash
curl --header "Authorization: Bearer ${KUBERNETES_USER_TOKEN}" \
     "https://${K8S_API_URL}/apis/token.dcloud.tydic.io/v1/namespaces/${VMI_NAMESPACE}/virtualmachines/${VMI_NAME}/vnc?duration=${DURATION}"
```

In this example, we use a bearer token to authenticate the user with the Kubernetes API server.
Kubernetes supports two main ways of authentication, token and TLS client certificates.
Additional methods can be configured using the authenticating proxy.
More information is in the [documentation](https://kubernetes.io/docs/reference/access-authn-authz/authentication/#authentication-strategies).

If the user is logged in using a token, then the token can be retrieved using:
```bash
KUBERNETES_USER_TOKEN=$(oc whoami -t)
```


### Revoking a token

Revoking a single token is not possible. 
All tokens associated with a VM can be revoked by deleting the `ServiceAccount` that was created for generating them.
It is in the same namespace as the VM, its name is `${VM_NAME}-vnc-access`, and it has `ownerReference` set to the VM.

```bash
kubectl delete serviceaccount --namespace "${VM_NAMESPACE}" "${VM_NAME}-vnc-access"
```

