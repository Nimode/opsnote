package cert

import (
	"bytes"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"fmt"
)

// ValidateCertificateChain 校验证书链中除叶证书外的每张中间证书都逐级参与叶证书签发。
// 仅验证链内连通性与签名，不强制依赖系统根证书信任库，以兼容自签名或私有 CA 证书。
func ValidateCertificateChain(certs []*x509.Certificate) error {
	if len(certs) == 0 {
		return fmt.Errorf("证书链不能为空")
	}
	if len(certs) == 1 {
		return nil
	}

	current := certs[0]
	unused := make([]*x509.Certificate, len(certs)-1)
	copy(unused, certs[1:])

	for len(unused) > 0 {
		matchedIdx := -1
		for i, candidate := range unused {
			if current.Equal(candidate) {
				continue
			}
			if !bytes.Equal(current.RawIssuer, candidate.RawSubject) {
				continue
			}
			if current.CheckSignatureFrom(candidate) == nil {
				matchedIdx = i
				break
			}
		}
		if matchedIdx == -1 {
			issuerName := current.Issuer.CommonName
			if issuerName == "" {
				issuerName = current.Issuer.String()
			}
			return fmt.Errorf("证书链包含无效或不匹配的中间证书，无法验证 %q 的签发关系", issuerName)
		}

		current = unused[matchedIdx]
		unused = append(unused[:matchedIdx], unused[matchedIdx+1:]...)
	}

	return nil
}

// ValidateCertificateKeyPairFromPEM 校验 PEM 证书链、私钥匹配性以及中间证书签发链。
func ValidateCertificateKeyPairFromPEM(certPEM, privkeyPEM string) (*x509.Certificate, crypto.PrivateKey, error) {
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(privkeyPEM))
	if err != nil {
		return nil, nil, fmt.Errorf("证书或私钥格式不正确，或两者不匹配: %w", err)
	}

	certs := make([]*x509.Certificate, 0, len(pair.Certificate))
	for i, der := range pair.Certificate {
		parsed, err := x509.ParseCertificate(der)
		if err != nil {
			if i == 0 {
				return nil, nil, fmt.Errorf("叶证书解析失败: %w", err)
			}
			return nil, nil, fmt.Errorf("证书链包含格式不正确的证书: %w", err)
		}
		certs = append(certs, parsed)
	}

	if err := ValidateCertificateChain(certs); err != nil {
		return nil, nil, err
	}

	return certs[0], pair.PrivateKey, nil
}
