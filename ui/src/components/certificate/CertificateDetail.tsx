import { useState } from "react";
import { CopyToClipboard } from "react-copy-to-clipboard";
import { useTranslation } from "react-i18next";
import { IconClipboard, IconDownload } from "@tabler/icons-react";
import { App, Button, Form, Input, Tag, Tooltip } from "antd";
import dayjs from "dayjs";
import { saveAs } from "file-saver";
import { revealPrivateKey } from "@/api/security";

import { type CertificateDetailData } from "@/domain/certificate";
import useRevealedPasswords from "@/hooks/useRevealedPasswords";
import { unwrapErrMsg } from "@/utils/error";

import CertificateDownloadModal from "./CertificateDownloadModal";

export interface CertificateDetailProps {
  className?: string;
  style?: React.CSSProperties;
  data: CertificateDetailData;
  publicOnly?: boolean;
}

const CertificateDetail = ({ data, publicOnly, ...props }: CertificateDetailProps) => {
  const { t } = useTranslation();

  const { message, notification } = App.useApp();
  const secrets = useRevealedPasswords();
  const versionedRecord = { id: data.id, updated: data.updated ?? "" };
  const privateKey = publicOnly ? "" : secrets.get(versionedRecord) || "";
  const [revealing, setRevealing] = useState(false);
  const reveal = async () => {
    setRevealing(true);
    try {
      await secrets.show(versionedRecord, () => revealPrivateKey(data.id));
    } catch (error) {
      notification.error({ title: "私钥读取失败", description: unwrapErrMsg(error) });
    } finally {
      setRevealing(false);
    }
  };

  return (
    <div {...props}>
      <Form layout="vertical">
        <Form.Item label={t("certificate.props.subject_name")}>
          <Input value={data.subjectName} variant="filled" placeholder="" />
        </Form.Item>

        <Form.Item label={t("certificate.props.subject_alt_names")}>
          {data.subjectAltNames ? (
            <div className="flex flex-wrap gap-1">
              {data.subjectAltNames.split(";").map((name, index) => (
                <Tag key={`${name}_${index}`}>{name}</Tag>
              ))}
            </div>
          ) : (
            <span>—</span>
          )}
        </Form.Item>

        <Form.Item label={t("certificate.props.issuer_name")}>
          <Input value={`${data.issuerName}`} variant="filled" placeholder="" />
        </Form.Item>

        <Form.Item label={t("certificate.props.issuer_org")}>
          <Input value={`${data.issuerOrg}`} variant="filled" placeholder="" />
        </Form.Item>

        <Form.Item label={t("certificate.props.validity")}>
          <Input
            value={`${dayjs(data.validityNotBefore).format("YYYY-MM-DD HH:mm:ss")} ~ ${dayjs(data.validityNotAfter).format("YYYY-MM-DD HH:mm:ss")}`}
            variant="filled"
            placeholder=""
            suffix={data.isRevoked ? <Tag color="error">{t("certificate.props.revoked")}</Tag> : <></>}
          />
        </Form.Item>

        <Form.Item label={t("certificate.props.serial_number")}>
          <Input value={data.serialNumber} variant="filled" placeholder="" />
        </Form.Item>

        <Form.Item label={t("certificate.props.key_algorithm")}>
          <Input value={data.keyAlgorithm} variant="filled" placeholder="" />
        </Form.Item>

        <Form.Item label={t("certificate.props.certificate")}>
          <div className="absolute -top-1.5 right-0 -translate-y-full">
            <Tooltip title={t("common.button.copy")}>
              <CopyToClipboard
                text={data.certificate}
                onCopy={() => {
                  message.success(t("common.text.copied"));
                }}
              >
                <Button size="small" type="text" icon={<IconClipboard size="1.25em" />}></Button>
              </CopyToClipboard>
            </Tooltip>
          </div>
          <Input.TextArea value={data.certificate} variant="filled" autoSize={{ minRows: 5, maxRows: 5 }} readOnly />
        </Form.Item>

        {!publicOnly && (
          <Form.Item label={t("certificate.props.private_key")}>
            <div className="absolute -top-1.5 right-0 -translate-y-full">
              <Tooltip title={t("common.button.copy")}>
                <CopyToClipboard
                  text={privateKey}
                  onCopy={() => {
                    message.success(t("common.text.copied"));
                  }}
                >
                  <Button disabled={!privateKey} size="small" type="text" icon={<IconClipboard size="1.25em" />}></Button>
                </CopyToClipboard>
              </Tooltip>
            </div>
            <Button className="mb-2!" loading={revealing} onClick={() => (privateKey ? secrets.hide(data.id) : void reveal())}>
              {privateKey ? "隐藏私钥" : "显示私钥（30 秒后自动隐藏）"}
            </Button>
            <Input.TextArea
              value={privateKey}
              placeholder="点击显示后读取私钥；窗口失焦时自动隐藏。"
              variant="filled"
              autoSize={{ minRows: 5, maxRows: 5 }}
              readOnly
            />
          </Form.Item>
        )}
      </Form>

      <div className="flex items-center justify-end">
        {publicOnly ? (
          <Button
            disabled={!data.certificate}
            icon={<IconDownload size="1.25em" />}
            type="primary"
            onClick={() => saveAs(new Blob([data.certificate], { type: "application/x-pem-file" }), `certificate-${data.id}.pem`)}
          >
            {t("common.button.download")}
          </Button>
        ) : (
          <CertificateDownloadModal
            data={data}
            trigger={
              <Button icon={<IconDownload size="1.25em" />} type="primary">
                {t("common.button.download")}
              </Button>
            }
          />
        )}
      </div>
    </div>
  );
};

export default CertificateDetail;
