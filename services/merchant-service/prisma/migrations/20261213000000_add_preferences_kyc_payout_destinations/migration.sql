-- AlterTable
ALTER TABLE "ApiKey" ADD COLUMN     "rawKey" VARCHAR(255);

-- AlterTable
ALTER TABLE "WebhookConfig" ADD COLUMN     "environment" TEXT NOT NULL DEFAULT 'LIVE',
ADD COLUMN     "secondaryExpiresAt" TIMESTAMP(3),
ADD COLUMN     "secondarySecret" TEXT;

-- CreateTable
CREATE TABLE "MerchantPreference" (
    "id" TEXT NOT NULL,
    "merchantId" TEXT NOT NULL,
    "isTestMode" BOOLEAN NOT NULL DEFAULT true,
    "defaultCurrency" TEXT NOT NULL DEFAULT 'ETB',
    "callbackUrl" TEXT,
    "returnUrl" TEXT,
    "refundWebhookUrl" TEXT,
    "retryPaymentInterval" INTEGER NOT NULL DEFAULT 60,
    "redirectTimeout" INTEGER NOT NULL DEFAULT 0,
    "dashboardTheme" TEXT NOT NULL DEFAULT 'CLASSIC',
    "transactionFeePayer" TEXT NOT NULL DEFAULT 'MERCHANT',
    "transferFeePayer" TEXT NOT NULL DEFAULT 'MERCHANT',
    "emailImportantNotifs" BOOLEAN NOT NULL DEFAULT true,
    "emailCustomerReceipts" BOOLEAN NOT NULL DEFAULT false,
    "transactionReceiptToMe" BOOLEAN NOT NULL DEFAULT true,
    "financeEmail" TEXT,
    "transferApprovalMethod" TEXT NOT NULL DEFAULT 'OTP',
    "approvalUrl" TEXT,
    "approvalSecret" TEXT,
    "version" INTEGER NOT NULL DEFAULT 1,
    "updatedAt" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "MerchantPreference_pkey" PRIMARY KEY ("id")
);

-- CreateTable
CREATE TABLE "MerchantPaymentMethod" (
    "id" TEXT NOT NULL,
    "merchantId" TEXT NOT NULL,
    "methodCode" TEXT NOT NULL,
    "isEnabled" BOOLEAN NOT NULL DEFAULT true,

    CONSTRAINT "MerchantPaymentMethod_pkey" PRIMARY KEY ("id")
);

-- CreateTable
CREATE TABLE "PayoutDestination" (
    "id" TEXT NOT NULL,
    "merchantId" TEXT NOT NULL,
    "currency" VARCHAR(3) NOT NULL,
    "country" VARCHAR(2) NOT NULL,
    "method" TEXT NOT NULL,
    "providerCode" TEXT NOT NULL,
    "accountRef" TEXT NOT NULL,
    "accountLast4" TEXT,
    "bankCode" TEXT,
    "accountName" TEXT,
    "createdAt" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updatedAt" TIMESTAMP(3) NOT NULL,

    CONSTRAINT "PayoutDestination_pkey" PRIMARY KEY ("id")
);

-- CreateTable
CREATE TABLE "KycProfile" (
    "id" TEXT NOT NULL,
    "merchantId" TEXT NOT NULL,
    "businessName" TEXT,
    "registrationNo" TEXT,
    "taxId" TEXT,
    "businessType" TEXT,
    "websiteUrl" TEXT,
    "supportEmail" TEXT,
    "addressLine1" TEXT,
    "city" TEXT,
    "state" TEXT,
    "postalCode" TEXT,
    "country" TEXT,
    "expectedVolume" TEXT,
    "representativeName" TEXT,
    "representativeDob" TEXT,
    "status" TEXT NOT NULL DEFAULT 'PENDING',
    "verifiedAt" TIMESTAMP(3),
    "createdAt" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updatedAt" TIMESTAMP(3) NOT NULL,
    "submittedAt" TIMESTAMP(3),
    "rejectionReason" TEXT,
    "reviewedAt" TIMESTAMP(3),
    "reviewedBy" TEXT,
    "tier" INTEGER NOT NULL DEFAULT 1,

    CONSTRAINT "KycProfile_pkey" PRIMARY KEY ("id")
);

-- CreateTable
CREATE TABLE "KycDocument" (
    "id" TEXT NOT NULL,
    "kycProfileId" TEXT NOT NULL,
    "documentType" TEXT NOT NULL,
    "s3Uri" TEXT NOT NULL,
    "verificationStatus" TEXT NOT NULL DEFAULT 'PENDING',
    "rejectionReason" TEXT,
    "createdAt" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "updatedAt" TIMESTAMP(3) NOT NULL,
    "fileName" TEXT,
    "contentType" TEXT,
    "sizeBytes" INTEGER,

    CONSTRAINT "KycDocument_pkey" PRIMARY KEY ("id")
);

-- CreateTable
CREATE TABLE "MerchantStatusChange" (
    "id" TEXT NOT NULL,
    "merchantId" TEXT NOT NULL,
    "fromStatus" TEXT NOT NULL,
    "toStatus" TEXT NOT NULL,
    "reason" TEXT NOT NULL,
    "actorId" TEXT NOT NULL,
    "createdAt" TIMESTAMP(3) NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT "MerchantStatusChange_pkey" PRIMARY KEY ("id")
);

-- CreateIndex
CREATE UNIQUE INDEX "MerchantPreference_merchantId_key" ON "MerchantPreference"("merchantId");

-- CreateIndex
CREATE UNIQUE INDEX "MerchantPaymentMethod_merchantId_methodCode_key" ON "MerchantPaymentMethod"("merchantId", "methodCode");

-- CreateIndex
CREATE UNIQUE INDEX "PayoutDestination_merchantId_currency_key" ON "PayoutDestination"("merchantId", "currency");

-- CreateIndex
CREATE UNIQUE INDEX "KycProfile_merchantId_key" ON "KycProfile"("merchantId");

-- CreateIndex
CREATE INDEX "MerchantStatusChange_merchantId_createdAt_idx" ON "MerchantStatusChange"("merchantId", "createdAt");

-- AddForeignKey
ALTER TABLE "MerchantPreference" ADD CONSTRAINT "MerchantPreference_merchantId_fkey" FOREIGN KEY ("merchantId") REFERENCES "Merchant"("id") ON DELETE CASCADE ON UPDATE CASCADE;

-- AddForeignKey
ALTER TABLE "MerchantPaymentMethod" ADD CONSTRAINT "MerchantPaymentMethod_merchantId_fkey" FOREIGN KEY ("merchantId") REFERENCES "Merchant"("id") ON DELETE CASCADE ON UPDATE CASCADE;

-- AddForeignKey
ALTER TABLE "PayoutDestination" ADD CONSTRAINT "PayoutDestination_merchantId_fkey" FOREIGN KEY ("merchantId") REFERENCES "Merchant"("id") ON DELETE CASCADE ON UPDATE CASCADE;

-- AddForeignKey
ALTER TABLE "KycProfile" ADD CONSTRAINT "KycProfile_merchantId_fkey" FOREIGN KEY ("merchantId") REFERENCES "Merchant"("id") ON DELETE CASCADE ON UPDATE CASCADE;

-- AddForeignKey
ALTER TABLE "KycDocument" ADD CONSTRAINT "KycDocument_kycProfileId_fkey" FOREIGN KEY ("kycProfileId") REFERENCES "KycProfile"("id") ON DELETE CASCADE ON UPDATE CASCADE;

-- AddForeignKey
ALTER TABLE "MerchantStatusChange" ADD CONSTRAINT "MerchantStatusChange_merchantId_fkey" FOREIGN KEY ("merchantId") REFERENCES "Merchant"("id") ON DELETE CASCADE ON UPDATE CASCADE;

