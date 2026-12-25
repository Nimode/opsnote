import dayjs from "dayjs";

import { type CertificateDetailData, type CertificateModel, type CertificateSourceType } from "@/domain/certificate";
import { type WorkflowRunModel } from "@/domain/workflowRun";
import { COLLECTION_NAME_CERTIFICATE, COLLECTION_NAME_WORKFLOW_OUTPUT, getPocketBase } from "./_pocketbase";

const pb = getPocketBase();
const pbco = pb.collection(COLLECTION_NAME_CERTIFICATE);

const _commonFields = [
  "id",
  "source",
  "serialNumber",
  "subjectName",
  "subjectAltNames",
  "issuerName",
  "issuerOrg",
  "keyAlgorithm",
  "validationPolicy",
  "validityNotBefore",
  "validityNotAfter",
  "validityInterval",
  "isRenewed",
  "isRevoked",
  "workflowRef",
  "created",
  "updated",
  "deleted",
];
const _expandFields = ["expand.workflowRef.id", "expand.workflowRef.name", "expand.workflowRef.description"];

export const list = async ({
  keyword,
  state,
  stateThreshold,
  source,
  sort = "-created",
  page = 1,
  perPage = 10,
}: {
  keyword?: string;
  state?: "expiringSoon" | "expired";
  stateThreshold?: number;
  source?: CertificateSourceType;
  sort?: string;
  page?: number;
  perPage?: number;
}) => {
  const filters: string[] = ["deleted=null"];
  if (source) filters.push(pb.filter("source = {:source}", { source }));
  if (keyword) {
    filters.push(pb.filter("(id={:keyword} || serialNumber={:keyword} || subjectName~{:keyword} || subjectAltNames~{:keyword})", { keyword }));
  }
  if (state === "expiringSoon") {
    filters.push(pb.filter("validityNotAfter<={:expiredAt}", { expiredAt: dayjs().add(stateThreshold!, "d").toDate() }));
    filters.push(pb.filter("validityNotAfter>@now"));
    filters.push(pb.filter("isRevoked=0"));
  } else if (state === "expired") {
    filters.push(pb.filter("validityNotAfter<=@now"));
  }

  return pbco.getList<CertificateModel>(page, perPage, {
    expand: ["workflowRef"].join(","),
    fields: [..._commonFields, ..._expandFields].join(","),
    filter: filters.join(" && "),
    sort: sort || "-created",
    requestKey: null,
  });
};

export type WorkflowCertificateArtifact =
  { key: string; kind: "record" | "snapshot"; certificate: CertificateDetailData } | { key: string; kind: "unavailable"; id: string };

export const listByWorkflowRunId = async (workflowRunId: string, startedAt: string) => {
  const outputRecords = await pb.collection(COLLECTION_NAME_WORKFLOW_OUTPUT).getFullList<{ outputs?: WorkflowRunModel["outputs"] }>({
    fields: "id,outputs",
    filter: pb.filter("runRef={:workflowRunId} && outputs!=null", { workflowRunId }),
    sort: "created,id",
    requestKey: null,
  });
  const prefix = COLLECTION_NAME_CERTIFICATE + "#";
  const outputs = outputRecords
    .flatMap(({ outputs }) => (Array.isArray(outputs) ? outputs : []))
    .filter(
      (output) =>
        output?.type === "ref" &&
        output.name === "certificate" &&
        typeof output.value === "string" &&
        output.value.startsWith(prefix) &&
        output.value.length > prefix.length
    );
  const options = { fields: [..._commonFields, "certificate"].join(","), sort: "created,id", requestKey: null };
  const runCertificates = await pbco.getFullList<CertificateModel>({
    ...options,
    filter: pb.filter("workflowRunRef={:workflowRunId}", { workflowRunId }),
  });
  const items: WorkflowCertificateArtifact[] = runCertificates.map((certificate) => ({ key: certificate.id, kind: "record", certificate }));
  const runCertificateIds = new Set(runCertificates.map(({ id }) => id));
  const references = [...new Set(outputs.filter((output) => !output.certificateSnapshot).map((output) => output.value.slice(prefix.length)))].filter(
    (id) => !runCertificateIds.has(id)
  );
  const legacyCertificates = new Map<string, CertificateModel>();
  for (let index = 0; index < references.length; index += 50) {
    const filter = references
      .slice(index, index + 50)
      .map((id) => pb.filter("id={:id}", { id }))
      .join(" || ");
    const records = await pbco.getFullList<CertificateModel>({ ...options, filter });
    for (const record of records) legacyCertificates.set(record.id, record);
  }
  const seenVersions = new Set<string>();
  for (const { value, certificateSnapshot } of outputs) {
    const id = value.slice(prefix.length);
    if (runCertificateIds.has(id)) continue;
    const legacy = legacyCertificates.get(id);
    const certificate = certificateSnapshot ?? (legacy && dayjs(legacy.updated).isBefore(dayjs(startedAt)) ? legacy : undefined);
    const version = JSON.stringify([id, certificate?.certificate, certificate?.serialNumber, certificate?.isRevoked]);
    if (seenVersions.has(version)) continue;
    seenVersions.add(version);
    const key = `${id}:${items.length}`;
    if (certificate) {
      items.push({ key, kind: "snapshot", certificate: { ...certificate, id, deleted: undefined } });
    } else {
      items.push({ key, kind: "unavailable", id });
    }
  }
  return {
    totalItems: items.length,
    items,
  };
};

export const get = async (id: string) => {
  return pbco.getOne<CertificateModel>(id, {
    expand: ["workflowRef"].join(","),
    fields: ["*", ..._expandFields].join(","),
    requestKey: null,
  });
};

export const remove = async (record: MaybeModelRecordWithId<CertificateModel> | MaybeModelRecordWithId<CertificateModel>[]) => {
  const deletedAt = dayjs.utc().format("YYYY-MM-DD HH:mm:ss");

  if (Array.isArray(record)) {
    const batch = pb.createBatch();
    for (const item of record) {
      batch.collection(COLLECTION_NAME_CERTIFICATE).update(item.id, { deleted: deletedAt });
    }
    const res = await batch.send();
    return res.every((e) => e.status >= 200 && e.status < 400);
  } else {
    await pbco.update<CertificateModel>(record.id!, { deleted: deletedAt });
    return true;
  }
};
