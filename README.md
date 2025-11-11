# DCloud Console Server

该项目为Kubernetes添加了两个新的API扩展，用于生成访问VNC和Serial控制台的限时令牌。

## 说明

项目包含两个容器

* api-server：提供申请token的k8s拓展api服务
* web-server:  提供用于访问远程控制台的web页面

## 安装

首先需要安装cert-manager，为后端api提供自签名证书

```bash
kubectl apply -f deploy/dcloud-console-server.yaml
```

## API文档
See the [API documentation](docs/api.md).

## 使用

先通过拓展API申请用于访问目标vm的控制台Token

申请vnc token

```sh
curl --header "Authorization: Bearer ${KUBERNETES_USER_TOKEN}" "https://${K8S_API_URL}/apis/token.dcloud.tydic.io/v1/namespaces/${VMI_NAMESPACE}/virtualmachines/${VMI_NAME}/vnc?duration=${DURATION}"
```

申请串行控制台 token

```sh
curl --header "Authorization: Bearer ${KUBERNETES_USER_TOKEN}" "https://${K8S_API_URL}/apis/token.dcloud.tydic.io/v1/namespaces/${VMI_NAMESPACE}/virtualmachines/${VMI_NAME}/console?duration=${DURATION}"
```

访问vnc控制台

```txt
http://{cluster-ip}:32002/vnc/?name={vmiName}&namespace={vmiNamespace}&token={token}
```

访问串行控制台

```txt
http://{cluster-ip}:32002/console/?name={vmiName}&namespace={vmiNamespace}&token={token}
```

## Web Console打开TLS

如果要使用https部署Web Console，请准备好浏览器可信的证书，按如下格式的secret创建

```yaml
apiVersion: v1
data:
  tls.crt: xxxxxx
  tls.key: xxxxxx
kind: Secret
metadata:
  name: dcloud-console-webserver-cert
  namespace: dcloud
type: kubernetes.io/tls
```

然后修改容器的启动命令并挂载secret：

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: dcloud-console-server
  namespace: dcloud
spec:
  template:
    spec:
      containers:
      - args:
        - --server-prot=8080
        - --disable-tls=false # 打开tls
        - --cert-dir=/tmp/dcloud-console-server-cert # 修改证书路径到挂载的位置
        command:
        - /webserver
        name: webserver
        volumeMounts:
        - mountPath: /tmp/dcloud-console-server-cert # 自行决定证书文件挂载位置
          name: webserver-cert
          readOnly: true
      volumes:
      - name: webserver-cert # 挂载证书的secret到容器
        secret:
          secretName: dcloud-console-webserver-cert
```

重新启动Pod后即可使用https访问web控制台页面

