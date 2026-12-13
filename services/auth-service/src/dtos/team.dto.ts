import { IsEmail, IsIn, IsNotEmpty, IsString, MaxLength, MinLength } from 'class-validator';
import { ASSIGNABLE_ROLES } from '../services/team.service';

export class InviteMemberDto {
  @IsEmail({}, { message: 'Must be a valid email' })
  @MaxLength(255)
  email!: string;

  // SUPER_ADMIN is for the platform's own team; TeamService refuses it anywhere else.
  @IsIn([...ASSIGNABLE_ROLES, 'SUPER_ADMIN'], { message: 'Role must be admin, developer or viewer' })
  role!: (typeof ASSIGNABLE_ROLES)[number] | 'SUPER_ADMIN';
}

export class ChangeRoleDto {
  @IsIn(ASSIGNABLE_ROLES as unknown as string[], { message: 'Role must be admin, developer or viewer' })
  role!: (typeof ASSIGNABLE_ROLES)[number];
}

export class AcceptInvitationDto {
  @IsNotEmpty()
  @IsString()
  @MaxLength(128)
  token!: string;

  @IsString()
  @MinLength(8, { message: 'Password must be at least 8 characters long' })
  @MaxLength(128)
  password!: string;
}
