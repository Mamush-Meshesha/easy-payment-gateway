import { IsNotEmpty, IsString, MaxLength, IsUrl, IsEnum, IsOptional } from 'class-validator';

export class CreateMerchantDto {
  @IsNotEmpty()
  @IsString()
  @MaxLength(255)
  legalName!: string;

  @IsNotEmpty()
  @IsString()
  @MaxLength(255)
  displayName!: string;

  @IsNotEmpty()
  @IsString()
  @MaxLength(3)
  country!: string;

  @IsNotEmpty()
  @IsString()
  @MaxLength(3)
  defaultCurrency!: string;

  @IsNotEmpty()
  @IsString()
  ownerEmail!: string;
}

export class GenerateApiKeyDto {
  @IsOptional()
  @IsString()
  name?: string;

  @IsOptional()
  @IsEnum(['TEST', 'LIVE'])
  environment?: 'TEST' | 'LIVE' = 'LIVE';

  // PUBLISHABLE keys are refused until the API limits what they can do:
  // today any valid key has full access, so a "publishable" key would be a
  // secret key under a misleading name.
  @IsOptional()
  @IsEnum(['SECRET'], { message: 'only SECRET keys can be created' })
  keyType?: 'SECRET' = 'SECRET';
}

export class CreateWebhookConfigDto {
  @IsNotEmpty({ message: 'Webhook URL is required' })
  @IsUrl({ require_tld: false }, { message: 'Must be a valid URL' })
  url!: string;

  @IsEnum(['TEST', 'LIVE'], { message: 'environment must be TEST or LIVE' })
  environment!: 'TEST' | 'LIVE';

  @IsOptional()
  events?: string[];

  @IsOptional()
  isActive?: boolean;
}

export class UpdateMerchantProfileDto {
  @IsString()
  @MaxLength(100)
  displayName!: string;
}
